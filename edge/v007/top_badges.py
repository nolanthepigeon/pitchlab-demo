"""Split only the existing workbench header labels, without hover annotations."""
from pathlib import Path

SCRIPT = "app.faf3b29ef307.js"
FILES = (SCRIPT, "app.css")

CSS = """
.tb .kpis .badge.member-strategy{color:var(--gold);border-color:#7b5f20;background:linear-gradient(90deg,#2a2110,#181208);box-shadow:0 0 18px #f2c45a22}
.tb .kpis .badge.member-data{color:#7dd3fc;border-color:#1e5c8a;background:linear-gradient(90deg,#0a2033,#091320)}
.tb .kpis .badge+.badge{margin-left:2px}
"""

BADGES = '''function headerBadges(user){
  return headerMembership(user).map(label=>{
    if(label==="策略会员")return '<span class="badge member-strategy">策略会员</span>';
    if(label==="数据会员")return '<span class="badge member-data">数据会员</span>';
    const color=user.tierBadgeColor?m(user.tierBadgeColor):"";
    const style=color?` style="border-color:${color};color:${color}"`:"";
    return `<span class="badge l${user.level}"${style}>${m(label)}</span>`;
  }).join("");
}
'''


def render(name, blob):
    if name == "app.css":
        return blob + CSS.encode()
    if name != SCRIPT:
        return blob
    text = blob.decode()

    def replace(old, new):
        nonlocal text
        if text.count(old)!=1:
            raise ValueError("Unexpected header near "+old[:65])
        text=text.replace(old,new,1)

    # Preserve the exact eligibility, precedence and fallback previously shown.
    replace('if(labels.length)return labels.join("　");', 'if(labels.length)return labels;')
    replace('return ["试用会员","策略会员","数据会员"].includes(fallback)', 'return [["试用会员","策略会员","数据会员"].includes(fallback)')
    replace(':"基础用户"):fallback||"基础用户";\n}', ':"基础用户"):fallback||"基础用户"];\n}\n\n'+BADGES)
    replace('    <span class="badge l${t.level}" title="${m(r)}" data-tip="${m(r)}"${p}>${m(headerMembership(t))}</span>', '    ${headerBadges(t)}')
    replace(',r=[headerMembership(t),Xd(t)].filter(Boolean).join(" · "),p=t.tierBadgeColor?` style="border-color:${m(t.tierBadgeColor)};color:${m(t.tierBadgeColor)}"`:""', '')
    assert text.count("Xd(")==1
    replace(text[text.index('function Xd(t)'):text.index('function fo(t)',text.index('function Xd(t)'))], '')
    return text.encode()


if __name__=='__main__':
    base=Path(__file__).resolve().parent
    stage=base.parent/'v007-top-badges'/'WenyinLocal'/'web'
    current=base.parents[1]/'outputs'/'WenyinLocal'/'web'
    stage.mkdir(parents=True,exist_ok=True)
    for name in FILES:
        (stage/name).write_bytes(render(name,(current/name).read_bytes()))
