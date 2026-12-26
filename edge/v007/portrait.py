"""One profile implementation for V007 desktop and Cloudflare."""
from pathlib import Path

ROOT = Path(__file__).resolve().parent


def adapt(name, text):
    if name == 'local_accounts.py':
        before = "    profile = json.loads(row['profile']) if row['profile'] else None"
        assert text.count(before) == 1
        text = text.replace(before, "    profile = effective_profile(json.loads(row['profile'])) if row['profile'] else None")
        a = text.index('PROFILE_GOALS = ')
        b = text.index('def save_profile(body, header):', a)
        text = text[:a] + (ROOT/'portrait_rules.py').read_text() + '\n\n' + text[b:]
        a = text.index('        if old and profile.keys() == PROFILE_GOALS:')
        b = text.index("        if old and profile['budget']", a)
        text = text[:a] + '        profile = score_profile(profile, effective_profile(old))\n' + text[b:]
    if name == 'local_ledger.py':
        a = text.index('def risk_profile(p):')
        b = text.index('def budget_bounds(', a)
        text = text[:a] + """def risk_profile(p):
    profile = local_accounts.effective_profile(p)
    if not profile:
        return None, .03, False
    return profile['risk'], profile['cap'], profile['sensitive']


""" + text[b:]
    return text


def style(name, blob):
    if name == 'app.css':
        return blob + b'\n' + (ROOT/'ui_src/portrait.css').read_bytes()
    return blob


def render(name, blob):
    if name == 'app.faf3b29ef307.js':
        text = blob.decode()
        a = text.index('const ao=[["fun","月度模拟预算"]')
        b = text.index('async function jp(t)', a)
        return (text[:a] + (ROOT/'ui_src/profile.js').read_text() + '\n' + text[b:]).encode()
    return style(name, blob)
