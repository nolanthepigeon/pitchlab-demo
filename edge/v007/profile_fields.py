"""Apply the three-field V007 profile to either original runtime at build time."""


def adapt(name, text):
    def replace(before, after):
        nonlocal text
        if text.count(before) != 1:
            raise ValueError(f'{name}: unexpected source for {before[:60]!r}')
        text = text.replace(before, after, 1)

    if name == 'local_accounts.py':
        replace(
            'def valid_profile(p):\n'
            '    # Keep the original two-question form independent of the later retest.',
            """PROFILE_GOALS = frozenset(('budget', 'target', 'cycle'))


def valid_profile(p):
    # Accept only the exact compact form or a complete validated legacy form.""")
        replace(
            "    texts = ('buyFrequency', 'playPref', 'leagues', 'infoSrcVal', 'infoSrcNote')",
            """    if p.keys() == PROFILE_GOALS:
        return (p['cycle'] in ('按月管理', '长期复利') and
                all(type(p[k]) in (int, float) and numbers[k][0] <= p[k] <= numbers[k][1]
                    for k in ('budget', 'target')))
    texts = ('buyFrequency', 'playPref', 'leagues', 'infoSrcVal', 'infoSrcNote')""")
        replace(
            "        if old and profile['budget'] != old['budget']:",
            """        if old and profile.keys() == PROFILE_GOALS:
            # Retain historical questionnaire answers on a goal-only edit.
            profile = {**old, **profile}
        if old and profile['budget'] != old['budget']:""")
    elif name == 'local_ledger.py':
        replace(
            "    risk = p.get('preference', '稳健')",
            """    risk = p.get('preference')
    if not risk:
        # Keep the existing numeric default without assigning a risk tier.
        return None, .03, False""")
        replace(
            "    freq = profile['freq']\n    fun = profile['fundType'] == 'fun'",
            "    freq = profile.get('freq')\n    fun = profile.get('fundType') == 'fun'")
        replace(
            "    visits = {'low':8,'mid':(days*4+6)//7,'high':days}[freq]",
            "    visits = {'low':8,'mid':(days*4+6)//7,'high':days}[freq] if fun else 0")
    return text
