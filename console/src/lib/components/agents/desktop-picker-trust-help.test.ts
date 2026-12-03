import { render } from 'svelte/server';
import { addMessages, init } from 'svelte-i18n';
import { beforeAll, describe, expect, it } from 'vitest';

import en from '$lib/i18n/locales/en.json';
import type { DesktopPickerManual } from '$lib/types';

import DesktopPickerTrustHelp from './desktop-picker-trust-help.svelte';

beforeAll(() => {
	addMessages('en', en);
	init({ fallbackLocale: 'en', initialLocale: 'en' });
});

const linux: DesktopPickerManual = {
	os: 'linux',
	cert_path: '/home/me/.relo/ca/ca.pem',
	sha1: 'AA',
	sha256: 'BB'.repeat(32),
	docs_url: 'https://example.test/guide',
	install:
		'mkdir -p "$HOME/.pki/nssdb" && { certutil -d "sql:$HOME/.pki/nssdb" -L >/dev/null 2>&1 || certutil -d "sql:$HOME/.pki/nssdb" -N --empty-password; } && certutil -d "sql:$HOME/.pki/nssdb" -A -t "C,," -n \'Relo Local CA\' -i \'/home/me/.relo/ca/ca.pem\'',
	remove: 'certutil -d "sql:$HOME/.pki/nssdb" -D -n \'Relo Local CA\'',
	check: 'certutil -d "sql:$HOME/.pki/nssdb" -L -n \'Relo Local CA\''
};

const mac: DesktopPickerManual = {
	...linux,
	os: 'darwin',
	cert_path: '/Users/me/.relo/ca/ca.pem',
	install:
		'\'/usr/bin/security\' \'add-trusted-cert\' \'-r\' \'trustRoot\' \'-p\' \'ssl\' \'-p\' \'basic\' \'-k\' "$HOME/Library/Keychains/login.keychain-db" \'/Users/me/.relo/ca/ca.pem\'',
	remove: '\'/usr/bin/security\' \'remove-trusted-cert\' \'/Users/me/.relo/ca/ca.pem\'',
	check: '\'/usr/bin/security\' \'dump-trust-settings\' | grep \'Relo Local CA\''
};

function markup(manual: DesktopPickerManual, busy = false): string {
	return render(DesktopPickerTrustHelp, {
		props: { manual, busy, oncheck: () => {} }
	}).body;
}

describe('the picker’s do-it-yourself panel', () => {
	it('shows the file, its fingerprint, the daemon’s command and where to read more', () => {
		const html = markup(linux);

		expect(html).toContain('/home/me/.relo/ca/ca.pem');
		expect(html).toContain('BB'.repeat(32));
		expect(html).toContain('mkdir -p "$HOME/.pki/nssdb"');
		expect(html).toContain('<pre');
		expect(html).toContain('href="https://example.test/guide"');
		expect(html).toContain('Do it yourself');
		expect(html).toContain('Copy');
		expect(html).toContain('Check again');
		// The instructions are the user's own store: nothing here asks for the
		// administrator the way Cowork's system-wide install does.
		expect(html).toContain('user trust store');
		expect(html).not.toContain('administrator approval');
	});

	it('names the Linux prerequisite the commands need', () => {
		expect(markup(linux)).toContain('libnss3-tools');
		expect(markup(mac)).not.toContain('libnss3-tools');
	});

	it('renders each system’s own command without claiming another one', () => {
		const macHtml = markup(mac);
		expect(macHtml).toContain('login.keychain-db');
		expect(macHtml).not.toContain('nssdb');

		const windows = markup({
			...linux,
			os: 'windows',
			cert_path: 'C:\\Users\\me\\.relo\\ca\\ca.pem',
			install: 'certutil -user -addstore -f Root "C:\\Users\\me\\.relo\\ca\\ca.pem"'
		});
		expect(windows).toContain('certutil -user -addstore');
		expect(windows).not.toContain('nssdb');
		expect(windows).not.toContain('login.keychain-db');
	});

	it('disables the read while the panel is busy', () => {
		expect(markup(linux, true)).toContain('disabled=""');
		expect(markup(linux, false)).not.toContain('disabled=""');
	});
});
