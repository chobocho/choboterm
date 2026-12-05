import * as fs from 'fs';
import * as path from 'path';
import {expect, test} from './fixtures';

// The English screen (i18n.ts) translates the page's Korean text as it
// appears. Names the user or a server gave are not the page's text, even
// when they happen to be a word of the dictionary.

test.beforeEach(async ({app}) => {
    const file = path.join(app.configDir, 'settings.json');
    const s = JSON.parse(fs.readFileSync(file, 'utf8'));
    fs.writeFileSync(file, JSON.stringify({...s, language: 'en'}));
    await app.page.reload();
    await expect(app.page.locator('#ok')).toHaveText('Connect');
});

test('folders named like a word of the screen keep their names', async ({app, ftp}) => {
    ftp.tree['/home/e2e'].push('삭제', '설정');
    ftp.tree['/home/e2e/삭제'] = [];
    ftp.tree['/home/e2e/설정'] = [];
    await app.host.fill('127.0.0.1');
    await app.port.fill(String(ftp.port));
    await app.page.locator('#ok').click();
    const body = app.page.locator('#fBody');
    await expect(body).toContainText('readme.txt');
    await expect(body.locator('tr.dir td:first-child')).toHaveText(['.. (parent folder)', 'logs', 'projects', '삭제', '설정']);
});

test('a session named like a word of the screen keeps its name', async ({app, server}) => {
    await app.host.fill('127.0.0.1');
    await app.port.fill(String(server.port));
    await app.page.locator('#saveSess').click();
    await app.page.locator('#sessName').fill('설정');
    await app.page.locator('#sessSaveOk').click();
    await expect(app.page.locator('#sessSaveOverlay')).toBeHidden();

    await expect(app.toast).toContainText('Session saved: ');
    await app.page.locator('#hostDrop').click();
    await expect(app.page.locator('#hostList')).toBeVisible();
    const item = app.page.locator('#hostList li:not(.head)').filter({hasText: '127.0.0.1'}).first();
    await expect(item).toContainText('설정');
    await expect(item).not.toContainText('Settings');
    await app.key('Escape');
    await app.page.locator('#ok').click();
    await expect(app.overlay).toBeHidden();
    await expect(app.activeTab.locator('.label')).toHaveText('설정');
});
