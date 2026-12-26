"""Locally reconcile pre-match markets without altering the original M0 forecast.

Minimize KL(grid || prior) + sum w * KL(marginal || market), subject
to a fixed 1X2 distribution. The solver is pure and uses no match outcome.
"""
from math import exp, fsum, isfinite, log
from functools import lru_cache
from itertools import combinations

import reference

CELLS = tuple((i, j) for i in range(11) for j in range(11))
SPF = tuple(reference.sign(i-j) for i, j in CELLS)
TTG = tuple(min(i+j, 7) for i, j in CELLS)
_CS = {key: i for i, key in enumerate(reference.CRS)}
CRS = tuple(_CS.get(f'{i}:{j}', (12, 17, 30)[k]) for k, (i, j) in zip(SPF, CELLS))
# Weights represent modelling choices, not estimates of predictive performance.
STRENGTH = {'rq': 2.0, 'ttg': 1.6, 'crs': 1.2}
WIDTHS = {'rq': 3, 'ttg': 8, 'crs': 31}


def _price_prob(prices, width):
    if not isinstance(prices, (tuple, list)) or len(prices) != width:
        return None
    if not all(type(x) in (int, float) and 1 < x <= 1e6 and isfinite(x) for x in prices):
        return None
    # Same search interval and power transform as M0, extended to 8/31 outcomes.
    inverse = [1 / x for x in prices]
    a, b = 0.5, 2.0
    for _ in range(54):
        k = (a+b)/2
        if sum(x**k for x in inverse) > 1:
            a = k
        else:
            b = k
    values = [x**((a+b)/2) for x in inverse]
    total = fsum(values)
    return [x / total for x in values]


def _aggregate(cells, groups, width):
    result = [0.] * width
    for value, group in zip(cells, groups):
        result[group] += value
    return result


def _tv(p, q):
    return 0.5 * fsum(abs(a-b) for a, b in zip(p, q))


@lru_cache(maxsize=128)
def _cuts(first, second, width):
    """Possible target buckets for every subset of the smaller partition."""
    reachable = [set() for _ in range(width)]
    for i, j in zip(first, second):
        reachable[i].add(j)
    cuts = []
    for mask in range(1, 1 << width):
        source = tuple(i for i in range(width) if mask & (1 << i))
        targets = set().union(*(reachable[i] for i in source))
        cuts.append((source, tuple(sorted(targets))))
    return cuts


def _conflict(first, source, second, target):
    """Minimum unavoidable TV discrepancy between these two partitions.

    Every subset of source buckets can send probability only to its neighbours.
    By the max-flow/min-cut theorem the largest deficit is the minimum unmatched
    mass. Enumerate at most 255 subsets by always starting with the smaller side.
    """
    if len(source) > len(target):
        first, source, second, target = second, target, first, source
    return max(0., max(sum(source[i] for i in subset) - sum(target[j] for j in adjacent)
                       for subset, adjacent in _cuts(first, second, len(source))))


def _anchor(cells, p):
    totals = _aggregate(cells, SPF, 3)
    factors = [a/b if a else 0. for a, b in zip(p, totals)]
    return [mass * factors[k] for mass, k in zip(cells, SPF)]


def _fit(prior, anchor, groups, targets, weights):
    # Mirror descent with a relative-smoothness bound from KL data processing.
    # Updates are simultaneous, so the market ordering does not set a priority.
    current = _anchor(prior, anchor)
    if not weights:
        return current, 0, True
    step = 1. / (1. + sum(weights.values()))
    base = [log(value) * step for value in prior]
    for iteration in range(1, 121):
        ratios = [initial + (1.-step)*log(max(value, 1e-300)) for initial, value in zip(base, current)]
        for key, weight in weights.items():
            partition = groups[key]
            actual = _aggregate(current, partition, len(targets[key]))
            adjust = [step * weight * (log(t) - log(max(v, 1e-300)))
                      for t, v in zip(targets[key], actual)]
            for i, j in enumerate(partition):
                ratios[i] += adjust[j]
        candidate = _anchor([exp(max(-680., min(680., z))) if anchor[k] else 0.
                             for k, z in zip(SPF, ratios)], anchor)
        if _tv(current, candidate) < 1e-10:
            return candidate, iteration, True
        current = candidate
    return current, iteration, False


def pace(p, local=None):
    """Shrink the prior goal tempo toward the pre-match historical rate.

    Match strength still comes from 1X2. No result in the current fixture is
    accessible. At 20 past matches per team the historical weight is 7.5%.
    """
    h,a=reference.rates(p)
    if not local:
        return h,a
    depth=min(local.get('teamSamples') or [0])
    forecast=sum(local.get('xg') or [0])
    if depth<1 or forecast<=0 or not isfinite(forecast):
        return h,a
    w=.15*depth/(depth+20)
    mult=1+w*(max(.7,min(1.3,forecast/(h+a)))-1)
    return h*mult,a*mult


def infer(game, p, local=None):
    """Return an 11×11 score distribution or None if there is no eligible 1X2.

    The supplied p may differ from the market. Optional prices must be complete
    and explicitly marked as quoted. Do not call this as an in-play forecaster.
    """
    flags = game.get('quoted') or {}
    prices = game.get('prices') or {}
    if (game.get('hg') is not None or game.get('ag') is not None or game.get('voided')
            or game.get('liveStatus') in ('finished', 'paused', 'cancelled', 'canceled')
            or not flags.get('spf') or not reference.valid(game.get('odds'))
            or not isinstance(p, (list, tuple)) or len(p) != 3
            or not all(type(x) in (float, int) and isfinite(x) and 0 <= x <= 1 for x in p)
            or abs(fsum(p)-1) > 1e-5):
        return None
    p = list(p) if abs(fsum(p) - 1) <= 1e-14 else [value/fsum(p) for value in p]
    hcap = game.get('hcap')
    valid_line = type(hcap) in (float, int) and -10 <= hcap <= 10 and hcap == int(hcap)
    line = int(hcap) if valid_line else 0
    groups = dict(rq=tuple(reference.sign(i-j+line) for i,j in CELLS), ttg=TTG, crs=CRS)
    prior = [x for row in reference.matrix(*pace(p,local)) for x in row]
    baseline = _anchor(prior, p)
    skipped, targets, floors, conflict = {}, {}, {}, {}
    for key, width in WIDTHS.items():
        if not flags.get(key):
            skipped[key] = '未采集有效报价'
            continue
        if key == 'rq' and (not valid_line or not line):
            skipped[key] = '让球数缺失、无效或为零'
            continue
        target = _price_prob(prices.get(key), width)
        if target is None:
            skipped[key] = '报价缺项或不合法'
            continue
        targets[key] = target
        floors[key] = conflict[key] = _conflict(SPF, p, groups[key], target)
    pairwise = {}
    for left, right in combinations(targets, 2):
        gap = _conflict(groups[left], targets[left], groups[right], targets[right])
        pairwise[left + '_' + right] = gap
        for key in (left, right):
            conflict[key] = max(conflict[key], gap)
    weights = {key: STRENGTH[key] / (1 + (gap / .08)**2) for key, gap in conflict.items()}
    mass, steps, converged = _fit(prior, p, groups, targets, weights)
    details = {}
    for key, target in targets.items():
        def error(cells):
            return _tv(_aggregate(cells, groups[key], len(target)), target)
        details[key] = dict(target=target, raw=error(prior), before=error(baseline), after=error(mass),
                            weight=weights[key], conflict=conflict[key], floor=floors[key])
    def weighted(field):
        return (fsum(v['weight'] * v[field] for v in details.values()) / fsum(weights.values())
                if weights else None)
    residual = weighted('after')
    worst = max(conflict.values(), default=0.)
    level = ('仅主判' if not weights else '低' if not converged or worst > .10 or residual > .10
             else '高' if len(weights) >= 2 and worst < .04 and residual < .04 else '中')
    probs = _aggregate(mass, SPF, 3)
    diagnostics = dict(used=list(targets), skipped=skipped, confidence=level, conflict=worst,
                       before=weighted('before'), after=residual, raw=weighted('raw'), markets=details,
                       pairwise=pairwise, iterations=steps, converged=converged,
                       anchorError=max(abs(x-y) for x,y in zip(p, probs)),
                       rawAnchorError=_tv(_aggregate(prior, SPF, 3), p))
    ordered = sorted(zip(CELLS, mass), key=lambda item: -item[1])
    return dict(grid=[mass[i:i+11] for i in range(0, 121, 11)], probs=p,
                goals=_aggregate(mass, TTG, 8), rq=_aggregate(mass, groups['rq'], 3) if valid_line else None,
                scores=[[f'{i}:{j}', value] for (i,j),value in ordered[:5]],
                scoreProbs=dict(zip(reference.CRS, _aggregate(mass, CRS, 31))),
                margins=dict(zip(map(str, range(-10, 11)),
                                 _aggregate(mass, (i-j+10 for i,j in CELLS), 21))),
                xg=[fsum(pair[k]*x for pair,x in zip(CELLS, mass)) for k in (0, 1)],
                diagnostics=diagnostics)
