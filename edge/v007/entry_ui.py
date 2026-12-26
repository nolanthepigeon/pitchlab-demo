"""Apply the V007 profile and workbench revision to both editions."""
from pathlib import Path

FILES=('app.faf3b29ef307.js','app.css')
parts=Path(__file__).resolve().parent/'ui_src'

def render(name, data):
    if name not in FILES:
        return data
    s=data.decode()
    def replace(old, new):
        nonlocal s
        if s.count(old)!=1:
            raise ValueError(f'{name}: unexpected source for {old[:70]}')
        s=s.replace(old,new,1)
    def block(start,end,filename):
        a=s.index(start)
        b=s.index(end,a)
        replace(s[a:b],(parts/filename).read_text()+'\n')
    if name=='app.css':
        replace('animation:tkScroll 140s linear infinite;','')
        replace('.ticker-bar:hover .tk-track{animation-play-state:paused}','')
        replace('@keyframes tkScroll{0%{transform:translateZ(0)}to{transform:translate3d(-50%,0,0)}}','')
        s+="""
.k-dlg.ob.goal-profile{width:min(560px,100%)}
.goal-profile .fld{margin-bottom:18px}
.goal-profile .fld:last-child{margin-bottom:0}
.goal-profile .num-unit input[type=number]{appearance:textfield;-moz-appearance:textfield}
.goal-profile .num-unit input::-webkit-inner-spin-button,.goal-profile .num-unit input::-webkit-outer-spin-button{-webkit-appearance:none;margin:0}
"""
        return s.encode()

    # Restrict the text edit to the public homepage. Account and login dialogs
    # are separate and still use the registered phone number.
    a=s.index('var Np=t=>[')
    b=s.index('function Rp()',a)
    home=s[a:b]
    assert home.count('手机')==5
    edited=home.replace('手机验证并','').replace('手机验证、','').replace('手机验证','')
    edited=edited.replace('填写虚拟预算、资金性质与参与频率','填写初始投入预算、期望收益率与期望收益完成周期')
    assert '手机' not in edited
    replace(home,edited)

    replace('function promptProfile(direct=false){','function promptProfile(){')
    replace('setTimeout(()=>promptProfile(direct),1000)','setTimeout(promptProfile,1000)')
    replace(' if(direct){Ra(false,null,user.phone,draft);return;}\n','')
    replace('promptProfile(true);','promptProfile();')
    # The success toast would overlap the first-profile actions on short screens.
    replace(' T(register?"注册成功 · 可查看基础赛事数据":"登录成功");',
            ' const showBrief=register&&firstProfileMissing(F());\n if(!showBrief)T(register?"注册成功 · 可查看基础赛事数据":"登录成功");')
    replace(' if(register&&firstProfileMissing(F())){',' if(showBrief){')
    replace('{Re();re=null}', '{Re()}')
    block('async function En(', '// The account dialogs', 'brief.js')
    block('var or=["毫无影响"', 'async function jp(t)', 'profile.js')
    replace('t.profile=aa(t.profile)', 't.profile=isGoalProfile(t.profile)?{...t.profile,risk:null}:aa(t.profile)')
    # Keep legacy questionnaires and password controls in the detail drawer.
    a=s.index('<div class="pf-top">',s.index('function Ip()'))
    b=s.index('<div class="ticket-cases">\n      <b>账户安全',a)
    replace(s[a:b], '${isGoalProfile(e)?goalDetails(e):`'+s[a:b]+'`}\n    ')
    replace('data-redo>重新测评</button>','data-redo>编辑档案</button>')

    block('function fr(){','function Ct(t,e=!1)', 'ticker.js')
    replace('var Ki="",Ea=1/0;', 'var Ea=1/0;')
    replace('se().dataset.ready=1,Ki="",se().innerHTML=', 'se().dataset.ready=1,se().innerHTML=')
    replace('se().addEventListener("click",yp)', 'startLiveTicker(A("#tk-host .ticker-bar")),se().addEventListener("click",yp)')
    replace('let i=JSON.stringify([e?.footerDisclaimer,S.notifications,S.feed?.revision]);i!==Ki&&A("#tk-host")&&(Ki=i,A("#tk-host").innerHTML=fr());','')
    return s.encode()
