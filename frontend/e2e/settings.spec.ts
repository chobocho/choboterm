import * as fs from 'fs';
import * as path from 'path';
import {expect, test} from './fixtures';

// The window and every browser page hold a copy of the settings. A page used
// to save its whole copy, undoing what another page had saved since it loaded.
test('a setting saved by this page keeps what another page saved meanwhile', async ({app}) => {
    await app.key('Escape');
    const saved = () => JSON.parse(fs.readFileSync(path.join(app.configDir, 'settings.json'), 'utf8'));

    // Another page (loaded after this one) adds a macro.
    const other = await app.page.context().newPage();
    await other.goto(app.url);
    await other.evaluate(async () => {
        const go = (window as any).go.app.App;
        const s = await go.GetSettings();
        s.macros = [{name: 'deploy', key: 'F5', text: 'make deploy', kind: ''}];
        await go.SaveSettings(s);
    });
    await expect.poll(() => saved().macros?.length).toBe(1);
    await other.close();

    // This page, whose copy has no macro, changes only its font size.
    await app.page.bringToFront();
    await app.key('Control+Equal');
    await expect(app.toast).toHaveText('글꼴 크기 16');
    await expect.poll(() => saved().fontSize).toBe(16);
    expect(saved().macros).toEqual([{name: 'deploy', key: 'F5', text: 'make deploy', kind: ''}]);
});
