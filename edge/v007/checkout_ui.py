"""Use the existing checkout dialog and receipt queue with V007 sandbox grants."""
from pathlib import Path
import checkout_mode

FILES=('app.faf3b29ef307.js','app.css')
UI=Path(__file__).resolve().parent/'ui_src'


def render(name,data):
    if name not in FILES or not checkout_mode.ENABLED:
        return data
    if name=='app.css':
        return data+b"""
.paid-receipt .qr-box.test-success{width:100%;height:102px;background:transparent;box-shadow:none;border:none}
.paid-receipt .test-success .qr-ok{background:transparent}
"""
    text=data.decode()
    def replace(old,new):
        nonlocal text
        if text.count(old)!=1:
            raise ValueError('Unexpected checkout source: '+old[:75])
        text=text.replace(old,new,1)

    # Retain the original product lookup, pricing, options and quote fields.
    start=text.index('async function wo(t,e="",s){')
    end=text.index('async function qr(t){',start)
    original=text[start:end]
    prefix,rest=original.split('if((await dt(')
    options,rest=rest.split(')).v!=="pay")return;let c=')
    quote,rest=rest.split(',f=await $l(')
    assert rest.startswith('n?"":i.id,d,i.cycleType,c);')
    replace(original,(UI/'test_checkout.js').read_text()+'\n'+prefix+
            'const c='+quote+';return testCheckoutDialog('+options+',n?"":i.id,i.cycleType,c)}')
    replace('const acknowledged=dt({kicker:Pn(),title:receipt.title,',
            'const acknowledged=order.testOnly?showTestReceipt(order,receipt):dt({kicker:Pn(),title:receipt.title,')
    replace('const refreshed=Xa();\n   await acknowledged;',
            'const refreshed=order.testOnly?Promise.resolve():Xa();\n   await acknowledged;')
    replace('${m(c.packageName||c.type)} · ${m(c.id)}',
            '${m(c.packageName||c.type)} · ${m(c.testOnly&&c.cashierNo||c.id)}')
    replace('${{pending:"待支付",review:"待核实",paid:"已到账",rejected:"已驳回"}[c.status]||"待确认"}',
            '${c.testOnly?"测试到账 · 未扣款":{pending:"待支付",review:"待核实",paid:"已到账",rejected:"已驳回"}[c.status]||"待确认"}')
    return text.encode()
