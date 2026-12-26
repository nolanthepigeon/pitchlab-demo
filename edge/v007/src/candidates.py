"""Walk-forward football model selection, with a fixed out-of-time evaluation window.

Python 3.9+, standard library only. Run python3 candidates.py to reproduce.
"""
import json
from collections import defaultdict
from itertools import groupby
from math import exp, log, sqrt
from pathlib import Path

import model

VALIDATE_FROM = '2025-01-01'
TEST_FROM = '2026-03-07'
TEST_TO = '2026-09-21'
DEFAULT = 'softmax'  # Selected on 2,176 validation matches ending 2026-03-06.
NAMES = {
    'baseline': '联赛频率基线',
    'poisson': '原版泊松',
    'elo': 'Elo 三项评分',
    'dynamic': '动态贝叶斯泊松',
    'softmax': '在线多项逻辑回归',
    'blend': '在线加权集成',
}
MEMBERS = ('poisson', 'elo', 'dynamic', 'softmax')
_clamp = model._clamp
_normalize = model._normalize


def _softmax(z):
    maximum = max(z)
    return _normalize([exp(x - maximum) for x in z])


class _Team:
    """State of one club within its own competition."""
    def __init__(self, promoted=False):
        self.last = None
        self.elo = -70. if promoted else 0.
        self.attack = -.10 if promoted else 0.
        self.weak = .10 if promoted else 0.
        self.va = self.vw = .080
        self.draws = self.matches = 0

    def prior(self, day):
        gap = day - self.last if self.last else 0
        fade = 2 ** (-gap / 600.)
        def var(v):
            return min(.10, fade * fade * v + .12 * (1 - fade * fade))
        return (self.elo * 2 ** (-gap / 800.), self.attack * fade, self.weak * fade,
                var(self.va), var(self.vw), min(gap, 14) if self.last else 7,
                (self.draws + 5) / (self.matches + 20))

    def learn(self, day, prior, played, conceded, draw, delta, x, y, opponent):
        elo, att, weak, va, vw, _, _ = prior
        self.elo = _clamp(elo + delta, -480., 480.)
        # Local Gaussian curvature approximation to a Poisson log likelihood.
        den_att = 1 + (va + opponent[4]) * x
        den_weak = 1 + (vw + opponent[3]) * y
        self.attack = _clamp(att + va * _clamp(played - x, -4., 4.) / den_att, -.85, .85)
        self.weak = _clamp(weak + vw * _clamp(conceded - y, -4., 4.) / den_weak, -.85, .85)
        self.va = va - va * va * x / den_att
        self.vw = vw - vw * vw * y / den_weak
        self.draws += int(draw)
        self.matches += 1
        self.last = day


class _Learner:
    """Shared outcome calibration and adaptive expert weights."""
    def __init__(self):
        self.weights = [[0.] * 8 for _ in range(3)]
        self.squared = [[8.] * 8 for _ in range(3)]
        self.evidence = [0.] * len(MEMBERS)

    def classify(self, features, start):
        # Multinomial logit with a fixed, probabilistic offset for sparse data.
        return _softmax([log(max(p, 1e-12)) + sum(w * x for w, x in zip(row, features))
                         for p, row in zip(start, self.weights)])

    def blend(self, probs):
        weights = [.05 + .80 * x for x in _softmax(self.evidence)]
        return [sum(w * probs[k][i] for w, k in zip(weights, MEMBERS)) for i in range(3)]

    def learn_day(self, forecasts):
        grads = [[0.] * 8 for _ in range(3)]
        likelihood = [0.] * len(MEMBERS)
        for f, actual in forecasts:
            points = f['all']
            for i, row in enumerate(grads):
                error = int(i == actual) - points['softmax'][i]
                for j, value in enumerate(f['features']):
                    row[j] += error * value
            for i, name in enumerate(MEMBERS):
                likelihood[i] += log(max(1e-12, points[name][actual]))
        center = sum(likelihood) / len(MEMBERS)
        for i, total in enumerate(likelihood):
            self.evidence[i] = .995 * self.evidence[i] + .12 * (total - center)
        for i, row in enumerate(grads):
            for j, value in enumerate(row):
                self.squared[i][j] += value * value
                self.weights[i][j] = (.999 * self.weights[i][j] +
                                      .065 * value / sqrt(self.squared[i][j]))


class _State:
    def __init__(self):
        self.original = defaultdict(model._League)
        self.clubs = {}
        self.learner = _Learner()

    def forecast(self, key, row):
        day, league, home, away = key
        base = self.original[league]
        # Candidate comparison is exclusively about match results, without prices.
        f = base.forecast(key, {})
        ha = self.clubs.get((league, home)) or _Team(base.n >= 240)
        aa = self.clubs.get((league, away)) or _Team(base.n >= 240)
        h, a = ha.prior(day), aa.prior(day)
        strength = (h[0] - a[0] + 55) * log(10) / 800
        elo = _normalize([exp(strength), .70, exp(-strength)])
        x = _clamp(base.hgoals / (base.n + 80) * exp(h[1] + a[2]), .3, 4.5)
        y = _clamp(base.agoals / (base.n + 80) * exp(a[1] + h[2]), .3, 4.5)
        dyn = model._distribution(x, y)
        p = dict(baseline=f['base'], poisson=f['raw'], elo=elo, dynamic=dyn[3])
        z = _clamp((h[0] - a[0]) / 175, -2., 2.)
        features = (1., z, abs(z), _clamp(x - y - .25, -2., 2.),
                    _clamp(x + y - 2.75, -1.5, 1.5),
                    (h[5] - a[5]) / 10., (h[6] + a[6] - .5) * 3,
                    (f['base'][1] - .25) * 5)
        start = [(e + d) * .5 for e, d in zip(elo, dyn[3])]
        p['softmax'] = self.learner.classify(features, start)
        p['blend'] = self.learner.blend(p)
        f.update(all=p, features=features, clubs=(ha, aa), priors=(h, a), rates2=(x, y),
                 dyn=dyn)
        return f

    def learn(self, batch):
        by_league = defaultdict(list)
        observed = []
        for key, row, f in batch:
            day, league, home, away = key
            by_league[league].append((key, row, f))
            hg, ag = row['hg'], row['ag']
            result = model._outcome(hg, ag)
            observed.append((f, result))
            p = f['all']['elo']
            k = 27. * (1 + .08 * min(4, abs(hg - ag)))
            shift = k * ((1., .5, 0.)[result] - p[0] - .5 * p[1])
            h, a = f['priors']
            x, y = f['rates2']
            ch, ca = f['clubs']
            ch.learn(day, h, hg, ag, result == 1, shift, x, y, a)
            ca.learn(day, a, ag, hg, result == 1, -shift, y, x, h)
            self.clubs[league, home], self.clubs[league, away] = ch, ca
        self.learner.learn_day(observed)
        for league, games in by_league.items():
            self.original[league].learn(games)


class _Stats:
    def __init__(self):
        self.total = model._Metrics()
        self.actual = [0] * 3
        self.pred = [0] * 3
        self.correct = [0] * 3
        self.class_losses = [0.] * 3
        self.leagues = defaultdict(model._Metrics)
        self.days = defaultdict(lambda: [0, 0., 0.])
        self.calibration = [[0, 0., 0] for _ in range(5)]

    def add(self, key, p, actual):
        day, league = key[:2]
        best = model._best(p)
        self.total.add(p, actual)
        self.leagues[league].add(p, actual)
        self.actual[actual] += 1
        self.pred[best] += 1
        self.correct[actual] += int(best == actual)
        self.class_losses[actual] -= log(max(1e-15, p[actual]))
        r = self.days[day]
        r[0] += 1
        r[1] -= log(max(p[actual], 1e-15))
        r[2] += sum((x - int(i == actual)) ** 2 for i, x in enumerate(p))
        cal = self.calibration[min(4, int(p[best] * 10) - 3)]
        cal[0] += 1
        cal[1] += p[best]
        cal[2] += int(best == actual)

    def report(self):
        out = self.total.report('')
        out.update(n=self.total.n, drawPicks=self.pred[1], hits=self.total.correct)
        out['perClass'] = {
            name: dict(actual=n, picks=k, hits=c, recall=round(c/n, 6) if n else None,
                       precision=round(c/k, 6) if k else None,
                       logLoss=round(loss/n, 6) if n else None)
            for name, n, k, c, loss in zip(model.LABELS, self.actual, self.pred,
                                            self.correct, self.class_losses)
        }
        out['leagues'] = {k: dict(n=v.n, **v.report('')) for k, v in self.leagues.items()}
        out['calibration'] = [
            dict(lo=lo, hi=hi, n=n, mean=round(m/n, 6), accuracy=round(h/n, 6))
            for (lo, hi), (n, m, h) in zip(((0.,.4),(.4,.5),(.5,.6),(.6,.7),(.7,1.)),
                                           self.calibration) if n
        ]
        return out


def _run(state, rows, measure=True):
    stats = {k: _Stats() for k in NAMES}
    for day, group in groupby(rows, key=lambda item: item[0][0]):
        batch = [(key, row, state.forecast(key, row)) for key, row in group]
        if measure:
            for key, row, f in batch:
                actual = model._outcome(row['hg'], row['ag'])
                for name, p in f['all'].items():
                    stats[name].add(key, p, actual)
        state.learn(batch)
    return stats


def _span(rows):
    return dict(n=len(rows), start=rows[0][1]['date'] if rows else None,
                end=rows[-1][1]['date'] if rows else None)


def _paired(candidate, reference):
    """Date-clustered standard error of the mean per-match difference."""
    if len(candidate.days) < 2:
        return None
    n, groups = candidate.total.n, len(candidate.days)
    out = {}
    for j, title in ((1, 'logLoss'), (2, 'brier')):
        diffs = [(v[0], v[j] - reference.days[day][j]) for day, v in candidate.days.items()]
        mean = sum(d for _, d in diffs) / n
        se = sqrt(groups / (groups - 1) * sum((d - size * mean) ** 2 for size, d in diffs)) / n
        out[title] = dict(delta=round(mean, 6), lo=round(mean - 1.96 * se, 6),
                          hi=round(mean + 1.96 * se, 6), days=groups)
    return out


def evaluate(history):
    completed = model._completed(history, before=model._day(TEST_TO) + 1)
    warm = [pair for pair in completed if pair[1]['date'] < VALIDATE_FROM]
    val = [pair for pair in completed if VALIDATE_FROM <= pair[1]['date'] < TEST_FROM]
    state = _State()
    _run(state, warm, measure=False)
    validation = _run(state, val)
    # Freeze the winner before generating any test forecasts.
    if len(val) < 100:
        best = 'poisson'
        reason = '验证样本不足 100 场，暂用原版泊松。'
    else:
        best = min(NAMES, key=lambda k: (validation[k].total.log_loss, validation[k].total.brier))
        reason = f'{NAMES[best]}在 {len(val)} 场前向验证中对数损失最低，同分时比较 Brier。'
    test_rows = [pair for pair in completed if pair[1]['date'] >= TEST_FROM]
    test = _run(state, test_rows)
    return dict(selected=best, name=NAMES[best], reason=reason,
                warmupN=len(warm), warmup=_span(warm), validation=_span(val),
                test=_span(test_rows), relativeToPoisson=_paired(test[best], test['poisson']),
                candidates=[dict(id=name, name=label, validation=validation[name].report(),
                                 test=test[name].report()) for name, label in NAMES.items()])


def external_test(history, later, selected=DEFAULT):
    """Frozen external check. Only post-test dates enter the second evaluation."""
    trained = model._completed(history, before=model._day(TEST_TO) + 1)
    extra = [(key, row) for key, row in model._completed(later) if row['date'] > TEST_TO]
    state = _State()
    _run(state, trained, measure=False)
    stats = _run(state, extra)
    return dict(selected=selected, name=NAMES[selected], trainN=len(trained), test=_span(extra),
                relativeToPoisson=_paired(stats[selected], stats['poisson']),
                candidates=[dict(id=name, name=label, test=stats[name].report())
                            for name, label in NAMES.items()])


def _details(f, key, row, selected):
    # Dates earlier than the selection decision use the original estimator.
    if key[0] < model._day(TEST_FROM):
        selected = 'poisson'
    p = f['all'][selected]
    market = model._market(row.get('odds'))
    weight = .5 if market else 0.
    f['market'], f['weight'] = market, weight
    f['probs'] = [(a + b) / 2 for a, b in zip(p, market)] if market else p
    if selected in ('dynamic', 'softmax', 'blend'):
        f['ph'], f['pa'], f['d'], f['raw'] = f['dyn']
    ai = model._details(f, key)
    ai.update(modelProbs=p, engine=selected, engineName=NAMES[selected])
    ai['reasons'][2] = (f'{NAMES[selected]}与归一化市场概率各占 50%' if market else
                        f'无有效三项赔率，使用{NAMES[selected]}')
    return ai


def predict_many(history, matches, selected=None):
    """Return the original AI schema plus engine, engineName. Only prior dates are trained."""
    selected = DEFAULT if selected is None else selected
    if selected not in NAMES:
        raise ValueError('未知候选模型')
    queries = sorted((model._key(m), i, m) for i, m in enumerate(matches))
    if not queries:
        return []
    state = _State()
    rows = model._completed(history, before=queries[-1][0][0])
    dates = groupby(rows, key=lambda item: item[0][0])
    current = next(dates, None)
    out = [None] * len(queries)
    for key, i, row in queries:
        while current and current[0] < key[0]:
            state.learn([(k, r, state.forecast(k, r)) for k, r in current[1]])
            current = next(dates, None)
        out[i] = _details(state.forecast(key, row), key, row, selected)
    return out


if __name__ == '__main__':
    import sys
    raw = json.loads((Path(__file__).parent / 'data/history.json').read_text(encoding='utf-8'))
    if '--recent' in sys.argv:
        import recent
        finished = [m for m in raw if m.get('hg') is not None and m['date'] <= TEST_TO]
        report = external_test(finished, recent.supplement(finished))
    else:
        report = evaluate(raw)
    print(json.dumps(report, indent=2, ensure_ascii=False))
