"""本地赛前概率模型。Python 3.9+，仅标准库。运行 python3 model.py 可回测。"""
from collections import defaultdict
from datetime import date
from functools import lru_cache
from itertools import groupby
from math import comb, exp, isfinite, log, sqrt

LABELS = ('主胜', '平局', '客胜')
SHORT = '胜平负'
MAX_GOALS = 23
RHO = -0.045       # 固定低比分相关系数，说明见 模型说明.md
FIRST_HALF = 0.45  # 无半场记录时的时间分配假设


def _clamp(value, lo, hi):
    return max(lo, min(hi, value))


def _normalize(values):
    total = sum(values)
    return [v / total for v in values]


def _outcome(h, a):
    return 0 if h > a else 1 if h == a else 2


def _best(p):
    return max(range(3), key=p.__getitem__)


@lru_cache(maxsize=4096)
def _day(iso):
    return date.fromisoformat(iso).toordinal()


def _key(row):
    if not all(isinstance(row.get(k), str) and row[k].strip()
               for k in ('date', 'league', 'home', 'away')):
        raise ValueError('请提供比赛日期、联赛和球队名称')
    league, home, away = (row[k].strip() for k in ('league', 'home', 'away'))
    if home == away:
        raise ValueError('主队和客队不能相同')
    return _day(row['date']), league, home, away


def _completed(history, leagues=None, before=None):
    """同日同联赛同主客队只保留最后一条有效赛果。"""
    rows = {}
    for row in history:
        if not isinstance(row, dict) or not all(
            type(row.get(k)) is int and 0 <= row[k] <= 99 for k in ('hg', 'ag')
        ):
            continue
        if leagues is not None and str(row.get('league', '')).strip() not in leagues:
            continue
        try:
            key = _key(row)
        except (ValueError, TypeError):
            continue
        if before is None or key[0] < before:
            rows[key] = row
    return sorted(rows.items())


def _market(odds):
    if not isinstance(odds, (list, tuple)) or len(odds) != 3:
        return None
    try:
        values = [float(x) for x in odds]
    except (ValueError, TypeError, OverflowError):
        return None
    if not all(isfinite(x) and 1 < x <= 10000 for x in values):
        return None
    return _normalize([1 / x for x in values])


def _poisson(rate):
    p = [exp(-rate)]
    for i in range(1, MAX_GOALS + 1):
        p.append(p[-1] * rate / i)
    return _normalize(p)


def _distribution(lh, la):
    home, away = _poisson(lh), _poisson(la)
    # P(0,0) 与 P(1,1) 各减 d，P(1,0) 与 P(0,1) 各加 d。
    d = RHO * home[1] * away[1]
    win, draw, smaller = d, -2 * d, 0.
    for p, q in zip(home, away):
        win += p * smaller
        draw += p * q
        smaller += q
    return home, away, d, [win, draw, 1 - win - draw]


class _League:
    """一条联赛时间线。赛前估计按日期批次生成，随后才学习整天的赛果。"""
    def __init__(self):
        self.teams = {}  # 进攻、失球倾向、上场日期、样本数
        self.hgoals, self.agoals = 120, 96  # 80 场先验
        self.half_goals, self.full_goals = FIRST_HALF * 200, 200
        self.results = [9, 5, 6]  # 20 场先验，仅用于联赛频率基线
        self.n = 0
        self.weight = 0.5
        self.priced = 0

    def profile(self, team, day):
        att, weakness, last, count = self.teams.get(team, (0., 0., day, 0))
        decay = 0.5 ** ((day - last) / 330.)
        return att * decay, weakness * decay, last, count

    def forecast(self, key, row):
        day, _, home, away = key
        a, b = self.profile(home, day), self.profile(away, day)
        lh = _clamp(self.hgoals / (80 + self.n) * exp(a[0] + b[1]), .30, 4.5)
        la = _clamp(self.agoals / (80 + self.n) * exp(b[0] + a[1]), .30, 4.5)
        ph, pa, d, raw = _distribution(lh, la)
        market = _market(row.get('odds'))
        weight = self.weight if market else 0.
        probs = ([(1 - weight) * x + weight * y for x, y in zip(raw, market)]
                 if market else list(raw))
        return dict(ph=ph, pa=pa, d=d, raw=raw, market=market, weight=weight,
                    probs=probs, rates=(lh, la), profiles=(a, b),
                    base=_normalize(self.results), n=self.n,
                    first_half=round(self.half_goals / self.full_goals, 3))

    def learn(self, batch):
        updates = defaultdict(lambda: [0., 0., 0])
        gradient, priced = 0., 0
        for key, row, f in batch:
            day, _, home, away = key
            hg, ag = row['hg'], row['ag']
            result = _outcome(hg, ag)
            if f['market']:
                gradient += (f['market'][result] - f['raw'][result]) / f['probs'][result]
                priced += 1
            self.results[result] += 1
            self.n += 1
            self.hgoals += min(hg, 8)
            self.agoals += min(ag, 8)
            ht = row.get('ht')
            if not isinstance(ht, (list, tuple)) or len(ht) != 2:
                ht = row.get('hhg'), row.get('hag')
            if all(type(h) is int and 0 <= h <= g for h, g in zip(ht, (hg, ag))):
                self.half_goals += sum(ht)
                self.full_goals += hg + ag
            for i, name in enumerate((home, away)):
                # 泊松对数似然关于对数进球率的梯度为 实际进球 - 预测均值。
                team = updates[name]
                team[0] += _clamp((hg, ag)[i] - f['rates'][i], -3., 3.)
                team[1] += _clamp((ag, hg)[i] - f['rates'][1 - i], -3., 3.)
                team[2] += 1
        for name, (att, weak, games) in updates.items():
            a, b, _, count = self.profile(name, day)
            step = .043 + .022 / sqrt(1 + count / 6)
            self.teams[name] = (
                _clamp(.98 * a + step * att / games, -.72, .72),
                _clamp(.98 * b + step * weak / games, -.72, .72),
                day, count + games)
        if priced:
            # 用历史赛果的对数似然在线学习市场权重，向 0.5 轻微收缩。
            self.priced += priced
            step = .048 / sqrt(1 + self.priced / 220.)
            self.weight = _clamp(self.weight + step * (
                gradient - .018 * priced * (self.weight - .5)), .10, .80)


@lru_cache(maxsize=512)
def _binom(n, fraction):
    return tuple(comb(n, i) * fraction ** i * (1 - fraction) ** (n - i)
                 for i in range(n + 1))


@lru_cache(maxsize=8192)
def _half(h, a, fraction):
    away = _binom(a, fraction)
    win = draw = smaller = 0.
    for i, x in enumerate(_binom(h, fraction)):
        win += x * smaller
        if i <= a:
            draw += x * away[i]
            smaller += away[i]
    return win, draw, max(0., 1 - win - draw)


def _details(f, key):
    day, _, home, away = key
    p, raw = f['probs'], f['raw']
    scales = [m / n for m, n in zip(p, raw)]
    goals, half_full, margins = [0.] * 8, [0.] * 9, defaultdict(float)
    scores, xg = [], [0., 0.]
    grid = [[0.] * 16 for _ in range(16)]
    for i, h in enumerate(f['ph']):
        for j, a in enumerate(f['pa']):
            result = _outcome(i, j)
            v = h * a
            if i <= 1 and j <= 1:
                v += f['d'] * (1 if i != j else -1)
            v *= scales[result]
            if v <= 1e-16:
                continue
            if i < 16 and j < 16:
                grid[i][j] = round(v, 12)
            xg[0] += i * v
            xg[1] += j * v
            goals[min(7, i + j)] += v
            margins[str(i - j)] += v
            scores.append((v, i, j))
            for half, value in enumerate(_half(i, j, f['first_half'])):
                half_full[half * 3 + result] += value * v

    profiles = f['profiles']
    counts = [t[3] for t in profiles]
    weak = min(counts) < 6
    stale = any(t[3] and day - t[2] > 180 for t in profiles)
    ranked = sorted(p, reverse=True)
    gap = ranked[0] - ranked[1]
    if weak or stale or ranked[0] < .45 or gap < .10:
        risk = '高'
    elif ranked[0] >= .65 and gap >= .25 and min(counts) >= 15:
        risk = '低'
    else:
        risk = '中'
    reasons = [
        f'{home}、{away}同联赛历史分别为 {counts[0]}、{counts[1]} 场',
        f'预计进球 {xg[0]:.2f} 比 {xg[1]:.2f}，首选领先次选 {gap * 100:.1f} 个百分点',
        f'赔率换算的归一化概率占综合预测的 {f["weight"]:.0%}'
        if f['market'] else '无有效三项赔率，仅使用进球模型'
    ]
    if weak:
        reasons.append('至少一队历史少于 6 场，采用联赛均值补充，谨慎解读')
    if stale:
        reasons.append('至少一队距上场已超过 180 天，历史强度已衰减')
    return dict(
        probs=p, modelProbs=raw, marketProbs=f['market'], marketWeight=f['weight'],
        pick=LABELS[_best(p)], confidence=round(ranked[0] * 100, 1),
        risk=risk, reasons=reasons, xg=[round(x, 3) for x in xg],
        scores=[[f'{i}:{j}', q] for q, i, j in sorted(scores, reverse=True)[:5]],
        goals=goals, margins=dict(margins), grid=grid,
        halfFull={SHORT[i // 3] + SHORT[i % 3]: v for i, v in enumerate(half_full)},
        samples=f['n'], teamSamples=counts, firstHalfShare=f['first_half']
    )


def _training_batch(states, group):
    batches = defaultdict(list)
    for key, row in group:
        league = key[1]
        batches[league].append((key, row, states[league].forecast(key, row)))
    return batches


def predict_many(history, matches):
    """按输入顺序返回预测。每场只使用严格早于该比赛日期的完场记录。"""
    queries = sorted((_key(row), i, row) for i, row in enumerate(matches))
    if not queries:
        return []
    states = defaultdict(_League)
    rows = _completed(history, {k[1] for k, _, _ in queries}, queries[-1][0][0])
    dates = groupby(rows, key=lambda item: item[0][0])
    current = next(dates, None)
    out = [None] * len(queries)
    for key, index, row in queries:
        while current and current[0] < key[0]:
            for league, batch in _training_batch(states, current[1]).items():
                states[league].learn(batch)
            current = next(dates, None)
        out[index] = _details(states[key[1]].forecast(key, row), key)
    return out


def predict(history, match):
    """返回单场赛前估计。传入 match 的实际比分不会用于本场预测。"""
    return predict_many(history, [match])[0]


class _Metrics:
    def __init__(self):
        self.n = self.correct = 0
        self.brier = self.log_loss = 0.

    def add(self, p, result):
        self.n += 1
        self.correct += int(_best(p) == result)
        self.log_loss -= log(max(p[result], 1e-15))
        self.brier += sum((v - (j == result)) ** 2 for j, v in enumerate(p))

    def report(self, prefix):
        out = {}
        for key, value in [('accuracy', self.correct), ('brier', self.brier),
                           ('logLoss', self.log_loss)]:
            label = prefix + key[0].upper() + key[1:] if prefix else key
            out[label] = round(value / self.n, 6) if self.n else None
        return out


def backtest(history):
    """前 80% 比赛日预热，后 20% 比赛日按天滚动赛前评估。"""
    rows = _completed(history)
    days = sorted({key[0] for key, _ in rows})
    cutoff = days[max(1, len(days) * 4 // 5)] if len(days) >= 2 else None
    states = defaultdict(_League)
    metrics = {name: _Metrics() for name in ('', 'baseline', 'model', 'market', 'paired')}
    picks = dict.fromkeys(LABELS, 0)
    actual = dict.fromkeys(LABELS, 0)
    buckets = [[0, 0., 0] for _ in range(5)]
    for day, group in groupby(rows, key=lambda item: item[0][0]):
        for league, batch in _training_batch(states, group).items():
            if cutoff and day >= cutoff:
                for _, row, f in batch:
                    result = _outcome(row['hg'], row['ag'])
                    pick = _best(f['probs'])
                    confidence = f['probs'][pick]
                    picks[LABELS[pick]] += 1
                    actual[LABELS[result]] += 1
                    bucket = buckets[min(4, int(confidence * 10) - 3)]
                    bucket[0] += 1
                    bucket[1] += confidence
                    bucket[2] += int(pick == result)
                    for name, key in (('', 'probs'), ('baseline', 'base'), ('model', 'raw')):
                        metrics[name].add(f[key], result)
                    if f['market']:
                        metrics['market'].add(f['market'], result)
                        metrics['paired'].add(f['probs'], result)
            states[league].learn(batch)
    n = metrics[''].n
    out = dict(n=n, trainN=len(rows) - n, marketN=metrics['market'].n,
               start=date.fromordinal(cutoff).isoformat() if cutoff else None,
               end=date.fromordinal(days[-1]).isoformat() if cutoff else None)
    for name, values in metrics.items():
        out.update(values.report(name))
    out['picks'], out['actual'] = picks, actual
    out['calibration'] = [
        dict(lo=lo, hi=hi, n=size, mean=round(total / size, 6),
             accuracy=round(hits / size, 6))
        for (lo, hi), (size, total, hits)
        in zip(((0., .4), (.4, .5), (.5, .6), (.6, .7), (.7, 1.)), buckets)
        if size
    ]
    return out


if __name__ == '__main__':
    import json
    import sys
    from pathlib import Path
    path = Path(sys.argv[1]) if len(sys.argv) > 1 else Path(__file__).parent / 'data/history.json'
    print(json.dumps(backtest(json.loads(path.read_text(encoding='utf-8'))),
                     ensure_ascii=False, indent=2))
