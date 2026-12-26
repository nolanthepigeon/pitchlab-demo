"""Add the current local club assets and resolve only missing fixture crests."""
from pathlib import Path
import re

root = Path(__file__).resolve().parent
ui = root/'ui_src'
app = 'app.faf3b29ef307.js'

def inject(blob):
    source = blob.decode()
    def patch(before, after):
        nonlocal source
        assert source.count(before) == 1, before
        source = source.replace(before, after)
    patch('function za(t,e,s=', (ui/'team_crests.js').read_text()+'\nfunction za(t,e,s=')
    for side in ('home', 'away'):
        key = side+'Logo'
        patch(f'a.meta?.{key}||a.meta?.sports?.{key}||""',f'matchCrest(a,"{side}")')
    return source.encode()

def assets():
    names=set(re.findall(r'"(teams/c500-[1-9][0-9]*\.(?:png|webp))"',(ui/'team_crests.js').read_text()))
    assert len(names)==48
    return names

def route(source):
    pos='      const asset = await env.ASSETS.fetch(request);'
    assert source.count(pos)==1
    return (ui/'fixture_crest.js').read_text()+'\n'+source.replace(pos,
        '      const crest = fixtureCrestRoute.exec(url.pathname);\n'
        '      if (crest) return fixtureCrest(crest[1], crest[2], request.method);\n'+pos)
