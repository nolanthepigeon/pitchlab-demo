# pitchlab-demo 630f999, internal/quant/model.go ScoreProfile and service/engine.go.
# Inserted in local_accounts.py by the desktop and Worker builds.
PROFILE_TIERS = {'保守': (.02, .25), '稳健': (.03, .33), '激进': (.05, .50)}


def valid_profile(p):
    if not isinstance(p, dict):
        return False
    options = {'preference': ('保守', '稳健', '激进', '进取'),
               'fundType': ('fun', 'bankroll'), 'freq': ('low', 'mid', 'high'),
               'cycle': ('按月管理', '长期复利'), 'infoSrc': ('none', 'web', 'app')}
    numbers = {'budget': (100, 1e8), 'target': (1, 50)}
    optional = {'playPref': ('', '单关稳健', '2串1组合', '防冷对冲', '高赔博弈'),
                'leagues': ('', '五大联赛', '欧冠欧联', '日职韩职澳超', '竞彩全赛事')}
    texts = ('infoSrcVal', 'infoSrcNote')
    # The client can submit answers, never the resulting tier or limits.
    if set(p).difference(options, numbers, optional, texts, ('family', 'behavior')):
        return False
    if any(p.get(k) not in choices for k, choices in options.items()):
        return False
    if any(p.get(k, '') not in choices for k, choices in optional.items()):
        return False
    if any(type(p.get(k)) not in (int, float) or not lo <= p[k] <= hi
           for k, (lo, hi) in numbers.items()):
        return False
    if any(not isinstance(p.get(k, ''), str) or len(p.get(k, '')) > 512 for k in texts):
        return False
    if p['infoSrc'] != 'none' and not p.get('infoSrcVal', '').strip():
        return False
    if type(p.get('family')) is not int or p['family'] not in range(4):
        return False
    behavior = p.get('behavior')
    return (isinstance(behavior, list) and len(behavior) == 3 and
            all(type(a) is int and a in range(3) for a in behavior))


def score_profile(p, previous=None):
    """Score a complete survey. Only server-held restrictions can carry over."""
    previous = previous or {}
    preference = '激进' if p['preference'] == '进取' else p['preference']
    sensitive = p['family'] >= 2
    chase = 2 in p['behavior']
    risk = preference
    if sensitive:
        risk = '保守'
    elif chase and risk == '激进':
        risk = '稳健'
    cap, kelly = PROFILE_TIERS[risk]
    if sensitive:
        cap = .01
    elif chase:
        cap = min(cap, .02)
    old_cap = previous.get('cap', 0)
    if 0 < old_cap < PROFILE_TIERS.get(previous.get('risk'), (0,))[0]:
        cap = min(cap, old_cap)
    result = dict(p, portraitVersion=2, preference=preference, risk=risk, cap=cap,
                  kelly=kelly, score=0, sensitive=sensitive, chaseRisk=chase,
                  drawdown=previous.get('drawdown') or 12)
    if previous.get('riskLimits'):
        result['riskLimits'] = previous['riskLimits']
    return result


def effective_profile(p):
    """Apply the legacy policy on read so rolling back preserves the original answers."""
    if not p:
        return None
    if p.get('portraitVersion') == 2:
        return p
    sensitive = bool(p.get('sensitive') or (p.get('family') or 0) >= 2)
    chase = bool(p.get('chaseRisk') or 2 in (p.get('behavior') or []))
    cap, kelly = PROFILE_TIERS['保守']
    if sensitive:
        cap = .01
    if (p.get('cap') or 0) > 0:
        cap = min(cap, p['cap'])
    return dict(p, portraitVersion=1, risk='保守', kelly=kelly, cap=cap,
                sensitive=sensitive, chaseRisk=chase)
