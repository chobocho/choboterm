// User preferences, stored by the Go side in %AppData%\choboterm\settings.json.

import {GetSettings, SaveSettings} from '../wailsjs/go/app/App';
import {config} from '../wailsjs/go/models';

export let settings: config.Settings = config.Settings.createFrom({
    fontSize: 15,
    fontUtf8: 'D2Coding',
    fontEucKr: 'GulimChe',
    theme: 'choboterm',
    cursorStyle: 'block',
    cursorBlink: true,
    scrollback: 5000,
    translucency: 'off',
    opacity: 85,
    glassGpu: false,
    pasteNoConfirm: false,
    keepAlive: 60,
    autoReconnect: true,
    logAuto: false,
    logDir: '',
    logRaw: false,
    logTime: true,
    consoleHeight: 0,
    updateCheck: false,
    cat: true,
    catIntro: false,
    dockerEngines: {} as Record<string, string>,
    language: '',
    highlight: {
        on: true,
        red: 'error, errors, fail, failed, failure, fatal, denied, refused, exception, panic, critical, 오류, 에러, 실패',
        yellow: 'warn, warning, warnings, timeout, deprecated, 경고',
        green: 'success, successful, succeeded, passed, 성공, 완료',
    },
    macros: [],
});

let timer = 0;

export async function loadSettings() {
    try {
        settings = await GetSettings();
        settings.macros ??= [];
    } catch {
        // Keep the defaults.
    }
    return settings;
}

// Changes not written yet. They are written onto the settings as stored
// now, not onto this page's copy from when it loaded: the window and each
// browser page have a copy, and saving a whole copy undid what the others had
// saved since (a macro added in the window was gone after Ctrl+wheel in a
// browser).
let pending: ((s: config.Settings) => void)[] = [];

async function flush() {
    const changes = pending;
    pending = [];
    let stored: config.Settings;
    try {
        stored = await GetSettings();
        stored.macros ??= [];
        for (const change of changes) change(stored);
    } catch {
        stored = settings; // can't read them: this page's copy is the best there is
    }
    await SaveSettings(stored).catch(() => undefined);
}

/** Changes settings and writes them shortly after (several quick changes are written once). */
export function saveSettings(change: (s: config.Settings) => void) {
    change(settings);
    pending.push(change);
    clearTimeout(timer);
    timer = window.setTimeout(flush, 300);
}

/**
 * Takes the macros as stored now (another page may have changed them), for
 * the macro window, which saves the whole list. Resolves to whether this
 * page's list changed.
 */
export async function refreshMacros() {
    if (pending.length > 0) return false; // this page's own edits come first
    try {
        const stored = (await GetSettings()).macros ?? [];
        if (pending.length > 0 || JSON.stringify(stored) === JSON.stringify(settings.macros)) return false;
        settings.macros = stored;
        return true;
    } catch {
        return false;
    }
}
