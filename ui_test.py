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
                              env={**os.environ, 'HOME':home}, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)

    def bridge(msg):
        assert msg['Action'] in ['status','save','remove','network','zone']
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
    page.fill('#zone','EXAMPLE.org')
    click('saveZone')
    page.locator('[data-action=connectDNS]').wait_for()
    assert 'home.example.org' in page.locator('#savedZone').inner_text()
    page.screenshot(path=str(root/'build/domain-setup.png'))
    page.keyboard.press('Escape')
    click('checks')
    assert '192.168.1.1' in page.locator('#modal').inner_text()
    assert page.locator('[data-action=probe]').count() == 0
    page.keyboard.press('Escape')
    click('tiles')
    assert page.locator('.tiles .ship').count() == 3
    click('table')
    page.locator('.table .ship').last.click()
    click('advanced')
    click('overview')
    click('edit')
    assert page.input_value('#host') == 'marzod.ships.example.org'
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
    page.screenshot(path=str(root/'build/connection.png'))
    assert page.input_value('#mapping') == ''
    page.select_option('#mapping','upnp')
    click('saveDirect')
    page.locator('#dialogError').wait_for()
    assert 'Confirm' in page.locator('#dialogError').inner_text()
    click('gateway')
    assert page.locator('#endpoint').is_visible()
    click('saveGateway')
    page.locator('#dialogError').wait_for()
    page.keyboard.press('Escape')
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
    # Render the README from a separate simulated session, without a live helper.
    demo = browser.new_page(viewport={'width':1376, 'height':880})
    demo.add_init_script("window.webkit={messageHandlers:{crusal:{postMessage(){}}}}")
    demo.goto((root/'ui/index.html').as_uri())
    ships = [dict(Name=name,Title=title,Port=8080+i) for i,(name,title) in enumerate([
        ('sampel-palnet','Home'), ('marzod','Workshop'), ('zod','Garden'),
        ('nus','Field notes'), ('nec','Studio')])]
    demo.evaluate('data=>window.receive(data)', dict(Action='status', Ships=ships, Enabled={},
        Config=dict(Domains={'sampel-palnet':'home.example.org','marzod':'workshop.example.org'},
                    Network=dict(Mode='direct',IP='192.168.1.50')), Expiry={}, IPs=['192.168.1.50']))
    demo.evaluate('document.fonts.ready')
    demo.screenshot(path=str(root/'build/overview.png'))
    demo.locator('[data-action=start]').click()
    assert demo.locator('[data-action=confirm]').is_disabled()
    demo.check('#consent')
    assert demo.locator('[data-action=confirm]').is_enabled()
    demo.keyboard.press('Escape')
    assert not errors,errors
    browser.close()
    helper.stdin.close()
    assert helper.wait(timeout=5)==0
    print('UI tests passed')
