"""Decorate the V007 match analysis tabs without changing their access checks."""

SCRIPT = 'app.faf3b29ef307.js'
TIP = '当日本场比赛，国内外赛前多维数据解析'

STYLES = """
#rep .wy-data-caret{display:inline-grid;place-items:center;width:17px;height:17px;border-radius:4px;border:1px solid #2a79bb;background:#102942;color:var(--cyan)}
#rep .wy-data-caret:before{content:"";width:6px;height:6px;border:solid currentColor;border-width:0 2px 2px 0;transform:translateY(-1px) rotate(45deg)}
#rep .wy-data[open] .wy-data-caret{transform:rotate(180deg)}
@container (max-width:440px){
  #rep .rtabs{padding-inline:5px;gap:2px}
  #rep .rtabs>button,#rep .wy-data>summary{padding-inline:5px;font-size:12.5px}
  #rep .wy-data.on>summary{display:inline-grid;grid-template-columns:auto auto;align-content:center;row-gap:0;line-height:1.3}
  #rep .wy-data.on>summary em{grid-column:1/-1;text-align:center}
  #rep .wy-data-menu{left:auto;right:0}
}
@container (max-width:300px){
  #rep .rtabs>button,#rep .wy-data>summary{padding-inline:2px;font-size:12px}
}
"""


def render(name, data: bytes) -> bytes:
    if name == 'app.css':
        return data + STYLES.encode()
    if name != SCRIPT:
        return data
    source = data.decode()
    edits = (
        ('data-t="gossip">系统研判</button>',
         'data-t="gossip">系统研判<span class="vtag open">VIP</span></button>'),
        ('<summary>数据类型 ▾',
         f'<summary data-tip="{TIP}" aria-description="{TIP}">'
         '<span>数据类型（免费）</span><span class="wy-data-caret" aria-hidden="true"></span>'),
    )
    for original, updated in edits:
        if source.count(original) != 1:
            raise ValueError(f'Unexpected match tab markup: {original}')
        source = source.replace(original, updated, 1)
    return source.encode()
