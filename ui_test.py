"""Run after build.sh with Python Playwright + Chromium. Isolated settings, no real ships."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
from playwright.sync_api import sync_playwright

root = Path(__file__).resolve().parent
with tempfile.TemporaryDirectory() as home, sync_playwright() as api:
    registry = Path(home) / 'Library/Application Support/orraah/orraah_ships.json'
    registry.parent.mkdir(parents=True)
    registry.write_text(json.dumps([{'name':n, 'nickname':n.title()} for n in ['nus', 'zod', 'marzod']]))
    helper = subprocess.Popen([root/'build/Crusal.app/Contents/MacOS/crusal-agent'],
                              env={**os.environ, 'HOME':home, 'CRUSAL_REGISTRY_ONLY':'1'}, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)

    def bridge(msg):
        assert msg['Action'] in ['status','save','remove','network','zone','assign','statistics','inspect']
        print(msg['Action'])
        print(json.dumps(msg), file=helper.stdin, flush=True)
        data = json.loads(helper.stdout.readline())
        data.update(Gateway='192.168.1.1', OSVersion='13.6.0', IPs=['192.168.1.50'], PublicKey='test-key')
        return data

    browser = api.chromium.launch()
    page = browser.new_page(viewport={'width':1376, 'height':880})
    page.set_default_timeout(3500)
    errors = []
    page.on('pageerror', lambda e: errors.append(e))
    page.expose_function('agent', bridge)
    page.add_init_script("window.webkit={messageHandlers:{windowAction:{postMessage(msg){window.testAction=msg}},crusal:{postMessage(msg){agent(msg).then(window.receive)}}}}")
    page.goto((root/'ui/index.html').as_uri())
    page.locator('.ship').first.wait_for()
    def click(action):
        page.locator(f'[data-action="{action}"]:visible').first.click()
    click('dns')
    assert not page.locator('#modal').is_visible()
    assert page.locator('nav [aria-current=page]').inner_text() == 'Domain setup'
    assert page.evaluate("getComputedStyle(document.body).backgroundImage") == 'none'
    assert page.evaluate("getComputedStyle(document.querySelector('#shell')).backgroundImage") == 'none'
    page.fill('#zone','bad/path')
    click('saveZone')
    page.locator('#error').wait_for()
    page.fill('#zone','EXAMPLE.org')
    page.evaluate("window.receive({...state, Action:'status', DNSStatus:'test'})")
    assert page.input_value('#zone') == 'EXAMPLE.org'
    click('saveZone')
    page.locator('[data-action=connectDNS]').wait_for()
    assert page.locator('#homeTarget').inner_text() == 'home.example.org'
    assert 'marzod.example.org' in page.locator('.addresses').inner_text()
    assert 'ships.example.org' not in page.locator('#workspace').inner_text()
    assert page.locator('#workspace [data-action=assign]').inner_text() == 'Assign 3 addresses'
    page.screenshot(path=str(root/'build/domain-setup.png'))
    click('checks')
    assert not page.locator('#modal').is_visible()
    assert '192.168.1.1' in page.locator('#workspace').inner_text()
    assert '*.example.org' in page.locator('#workspace').inner_text()
    assert page.locator('[data-action=probe]').count() == 0
    click('ships')
    click('tiles')
    assert page.locator('.tiles .ship').count() == 3
    click('table')
    page.locator('.table .ship').last.click()
    click('advanced')
    click('overview')
    click('edit')
    assert page.input_value('#host') == 'marzod.example.org'
    page.fill('#host','bad/path')
    click('save')
    page.locator('#dialogError').wait_for()
    page.fill('#host','A.example.org')
    click('save')
    page.locator('#modal').wait_for(state='hidden')
    assert "running" in page.locator(".port-issue").inner_text()
    assert page.locator('[data-action="start"]').count() == 0
    click('domains')
    assert page.locator('.ship').count() == 1
    assert 'a.example.org' in page.locator('.ship').inner_text()
    click('settings')
    click('summary')
    copied = page.evaluate("window.testAction.value")
    assert copied == page.locator("#summary").text_content()
    assert "Saved domains: 1" in copied and "13.6.0" in copied
    for private in ('marzod', 'example.org', '192.168', 'test-key', home):
        assert private not in copied
    click('feedback')
    assert page.evaluate("window.testAction.action") == 'feedback'
    page.keyboard.press('Escape')
    click('connection')
    page.evaluate("document.querySelector('#toast').hidden=true")
    page.screenshot(path=str(root/'build/connection.png'))
    assert page.input_value('#mapping') == ''
    page.select_option('#mapping','upnp')
    click('saveDirect')
    page.locator('#error').wait_for()
    assert 'Confirm' in page.locator('#error').inner_text()
    assert not page.locator('#modal').is_visible()
    assert page.locator('nav [data-action=refresh]').count() == 0
    click('gateway')
    assert page.locator('#endpoint').is_visible()
    page.fill('#endpoint','invalid')
    page.evaluate("window.receive({...state, Action:'status', DNSStatus:'updated'})")
    assert page.input_value('#endpoint')=='invalid'
    click('saveGateway')
    page.locator('#error').wait_for()
    click('statistics')
    page.locator('.trend').first.wait_for()
    page.locator('[data-metric=CPU]').click()
    page.locator('[data-period="1h"]').click()
    page.wait_for_selector('[data-period="1h"][aria-pressed=true]')
    click('domains')
    click('edit')
    click('remove')
    click('forget')
    page.locator('.empty').first.wait_for()
    click('ships')
    page.fill('#search','marzod')
    assert page.locator('.ship').count() == 1
    click('dismiss')
    click('settings')
    page.check('#mono')
    page.keyboard.press('Escape')
    click('dns')
    click('assign')
    page.locator('#workspace [data-action=assign]').wait_for(state='detached')
    assert page.evaluate('state.Enabled') == {}
    click('checks')
    page.select_option('#testHost','zod')
    assert 'zod.example.org' in page.locator('.checks').last.inner_text()
    page.screenshot(path=str(root/'build/checks.png'))
    for action in ('dns','checks'):
        click(action)
        page.set_viewport_size({'width':985, 'height':625})
        assert page.evaluate('document.querySelector("main").scrollWidth <= document.querySelector("main").clientWidth')
    click('domains')
    assert page.locator('.ship').count() == 3
    # Render the README from a separate simulated session, without a live helper.
    demo = browser.new_page(viewport={'width':1376, 'height':880})
    demo.on('pageerror',lambda e:errors.append(e))
    demo.add_init_script("window.webkit={messageHandlers:{crusal:{postMessage(){}}}}")
    demo.goto((root/'ui/index.html').as_uri())
    ships = [dict(Name=name,Title=title,Port=8080+i) for i,(name,title) in enumerate([
        ('sampel-palnet','Home'), ('marzod','Workshop'), ('zod','Garden'),
        ('nus','Field notes'), ('nec','Studio')])]
    demo.evaluate("window.receive({Action:'status',Ships:[],Enabled:{},Config:{Domains:{},Network:{Mode:'direct'}},Expiry:{},IPs:[]})")
    assert demo.locator('#list [data-action=choosePier]').is_visible()
    ships[-1].update(Title='~nec', Source='Terminal')
    demo.evaluate('data=>window.receive(data)', dict(Action='status', Ships=ships, Enabled={},
        Config=dict(Zone='example.org', Domains={'sampel-palnet':'sampel-palnet.example.org','marzod':'marzod.example.org'},
                    Network=dict(Mode='direct',IP='192.168.1.50')), Expiry={}, IPs=['192.168.1.50']))
    assert demo.locator('#choosePier').is_visible()
    assert 'Terminal' in demo.locator('.ship').last.inner_text()
    demo.evaluate('document.fonts.ready')
    demo.screenshot(path=str(root/'build/overview.png'))
    demo.locator('[data-action=start]').click()
    assert demo.locator('[data-action=confirm]').is_disabled()
    demo.check('#consent')
    assert demo.locator('[data-action=confirm]').is_enabled()
    demo.keyboard.press('Escape')
    demo.locator('nav [data-action=checks]').click()
    demo.locator('[data-action=diagnose]').click()
    demo.evaluate("""window.receive({...state, Action:'diagnose', Checks:{
        Host:'sampel-palnet.example.org', Resolution:'Matches target IPv4', Home:'Matches target IPv4',
        WildcardHost:'*.example.org', Wildcard:'Matches target IPv4'}})""")
    assert demo.locator('#workspace').inner_text().count('Matches target IPv4') == 3
    demo.select_option('#testHost','marzod')
    assert demo.locator('#workspace').inner_text().count('Matches target IPv4') == 2
    demo.evaluate("""window.receive({...state, Config:{...state.Config, Zone:'example.org',
        Domains:{marzod:'marzod.ships.example.org'}}, Enabled:{'marzod.ships.example.org':'marzod'}})""")
    demo.locator('nav [data-action=checks]').click()
    assert '*.ships.example.org' in demo.locator('#workspace').inner_text()
    assert demo.locator('#workspace').inner_text().count('Matches target IPv4') == 1
    demo.evaluate("""window.receive({...state, Action:'probe', Probe:{Host:'marzod.ships.example.org',
        Expires:Date.now()/1000+180, URL:'https://marzod.ships.example.org/check'}})""")
    assert demo.locator('[data-action=copyProbe]').is_visible()
    demo.evaluate("window.receive({...state, Action:'probeStatus', Probe:{...state.Probe, Received:true}})")
    assert demo.locator('.probe-ok').is_visible()
    demo.locator('nav [data-action=domains]').click()
    demo.locator('[data-action=edit]:visible').click()
    assert demo.input_value('#host') == 'marzod.ships.example.org'
    demo.locator('[data-action=shorten]').click()
    assert demo.input_value('#host') == 'marzod.example.org'
    demo.keyboard.press("Escape")
    demo.evaluate("""window.receive({...state,Action:"status", Ships:state.Ships.map((s,i)=>({...s,
        Runtime:"4.6",Size:Math.round(2.1e9+i*8e8),Loom:"32",Folder:s.Name})),
        Trends:Object.fromEntries(state.Ships.map((s,i)=>[s.Name,Array.from({length:12},(_,j)=>({
           At:1700000000+j*3600,Size:2e9+i*8e8+j*1e7+Math.sin(j)*1e7,CPU:10+j,Packets:12*j
        }))]))})""")
    demo.locator('nav [data-action=statistics]').click()
    assert demo.locator('.trend svg').count()==5
    demo.screenshot(path=str(root/'build/statistics.png'))
    demo.locator('[data-metric=Packets]').click()
    demo.locator('nav [data-action=ships]').click()
    demo.locator('[data-action=advanced]:visible').first.click()
    demo.evaluate("""window.receive({Action:'inspected',Name:selected, Uptime:'04:23', Parent:'~zod', Life:'1', Rift:'0', Ames:'33445', Output:[
      '%base','  /sys/kelvin: [%zuse 408]','  %cz hash: 0v5.fake.mock','  app status: running','  source ship: ~zod','::',
      '%landscape','  %cz hash: 0v7.fake.mock','  app status: running', '  pending updates: ~', '::'
    ].join('\\n')})""")
    assert demo.locator('.desks tbody tr').count()==2
    assert '%zuse 408' in demo.locator('.facts').first.inner_text()
    demo.screenshot(path=str(root/'build/advanced.png'))
    demo.locator('[data-desk=landscape]').click()
    demo.evaluate("""window.receive({Action:'inspected',Name:selected,Desk:'landscape',Output:'%landscape\\n  app status: running'})""")
    assert '%landscape' in demo.locator('#vatOutput').inner_text()
    demo.locator('[data-switch=zod]').click()
    assert '~zod' in demo.locator('.advanced .identity').inner_text()
    demo.evaluate("window.updateAvailable('0.5.0')")
    assert demo.locator('#updateOffer').is_visible()
    assert not errors,errors
    browser.close()
    helper.stdin.close()
    assert helper.wait(timeout=5)==0
    print('UI tests passed')
