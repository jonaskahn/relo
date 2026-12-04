# Trust the Relo certificate yourself

Relo's Claude Desktop switches need your computer to trust one certificate: **Relo Local CA**. Relo normally asks
your system for that itself and shows the system's own approval dialog. This page is for when it cannot, when you
turned the dialog down, or when you would rather do it by hand. It also shows how to check the certificate and how to
remove it.

There are two switches, and they read two different trust stores:

| Switch | Where the certificate goes | Who reads it |
|---|---|---|
| **Desktop picker** | Your own user trust store | Claude Desktop, running as you |
| **Route Cowork** | The system-wide trust | Cowork's virtual machine, which copies the system's trust when it starts |

Install only the one your switch needs. The Desktop picker never needs the system-wide trust.

## What the certificate is

- It is created on your machine the first time you use proxy mode. It lives in `~/.relo/ca/ca.pem`
  (on Windows, `%USERPROFILE%\.relo\ca\ca.pem`), with its private key `ca.key` beside it.
- It is **limited to two names**, `claude.ai` and `api.anthropic.com`, and excludes every IP address. A
  system that honours name constraints, which macOS, Windows and Linux do, will not accept it for any
  other site.
- Trusting it system-wide makes **every app and every user** on this computer accept a certificate Relo
  issues for those two names. Anything that runs as you can read `ca.key`. Install it only if you accept
  that. Anthropic's terms may treat intercepting its traffic as a violation, and an account can be
  suspended.
- Relo removes it for you when Claude Desktop leaves proxy mode, is removed, or Relo is uninstalled. Turning
  Route Cowork off alone leaves the system-wide trust in place until you remove it.

## Check that the file is the right one

Before you trust anything, confirm the file's SHA-256 fingerprint matches the one Relo shows in the
console (it is the same value in the "Do it yourself" panel).

```sh
# macOS and Linux
openssl x509 -in ~/.relo/ca/ca.pem -noout -fingerprint -sha256
```

```powershell
# Windows
certutil -hashfile "$env:USERPROFILE\.relo\ca\ca.pem" SHA256
```

The value must equal the fingerprint in the console, ignoring colons and letter case. If it does not,
stop and do not trust the file.

## macOS

### Desktop picker: your login keychain

Run this as yourself. It writes a trust setting for your own account only, and Relo's own install never needs an
administrator for it.

Install:

```sh
security add-trusted-cert -r trustRoot -p ssl -p basic -k "$HOME/Library/Keychains/login.keychain-db" ~/.relo/ca/ca.pem
```

Remove (the second command drops the keychain copy):

```sh
security remove-trusted-cert ~/.relo/ca/ca.pem
security delete-certificate -Z <SHA-1 fingerprint> "$HOME/Library/Keychains/login.keychain-db"
```

Check:

```sh
security dump-trust-settings | grep "Relo Local CA"
```

### Route Cowork: the administrator domain

Run it as yourself, not under `sudo`: macOS asks you for your administrator password in its own dialog, and a command
run as root has no screen to ask on and is refused.

Install:

```sh
security add-trusted-cert -d -r trustRoot -p ssl -p basic ~/.relo/ca/ca.pem
```

Remove (the second line only matters if the certificate was also copied into the System keychain):

```sh
security remove-trusted-cert -d ~/.relo/ca/ca.pem
sudo security delete-certificate -Z <SHA-1 fingerprint> /Library/Keychains/System.keychain
```

Check:

```sh
security dump-trust-settings -d | grep "Relo Local CA"
```

You can also use Keychain Access: drag the file into **login** (desktop picker) or **System** (Route Cowork), open it,
expand **Trust** and set **Secure Sockets Layer (SSL)** to **Always Trust**. Apple's guide:
<https://support.apple.com/guide/keychain-access/welcome/mac>.

## Windows

### Desktop picker: your own Root store

Install:

```bat
certutil -user -addstore -f Root "%USERPROFILE%\.relo\ca\ca.pem"
```

Remove:

```bat
certutil -user -delstore Root <SHA-1 fingerprint>
```

Check:

```bat
certutil -user -store Root <SHA-1 fingerprint>
```

### Route Cowork: the machine's Root store

Run these in a Command Prompt opened **as administrator**.

Install:

```bat
certutil -addstore -f Root "%USERPROFILE%\.relo\ca\ca.pem"
```

Remove:

```bat
certutil -delstore Root <SHA-1 fingerprint>
```

Check:

```bat
certutil -store Root <SHA-1 fingerprint>
```

Microsoft's documentation: <https://learn.microsoft.com/windows-server/administration/windows-commands/certutil>.

## Linux

### Desktop picker: your user NSS database

Chromium-based apps, which includes Electron apps such as Claude Desktop, read your user NSS database. The commands
need `certutil` from NSS: install `libnss3-tools` on Debian/Ubuntu, `nss-tools` on Fedora/RHEL, or `nss` on Arch. Run
them as your normal user, never with `sudo`.

Install (the first part creates the database when the machine has none yet, which is what Relo's own install does
before it imports):

```sh
mkdir -p "$HOME/.pki/nssdb" && { certutil -d "sql:$HOME/.pki/nssdb" -L >/dev/null 2>&1 || certutil -d "sql:$HOME/.pki/nssdb" -N --empty-password; } && certutil -d "sql:$HOME/.pki/nssdb" -A -t "C,," -n "Relo Local CA" -i ~/.relo/ca/ca.pem
```

Remove:

```sh
certutil -d "sql:$HOME/.pki/nssdb" -D -n "Relo Local CA"
```

Check:

```sh
certutil -d "sql:$HOME/.pki/nssdb" -V -n "Relo Local CA" -u L
```

### Route Cowork: the system trust

Use the line for your distribution. These need the administrator, and Cowork's virtual machine reads the result.

| Distribution | Install | Remove |
|---|---|---|
| Debian, Ubuntu | `sudo cp ~/.relo/ca/ca.pem /usr/local/share/ca-certificates/relo-local-ca.crt && sudo update-ca-certificates` | `sudo rm /usr/local/share/ca-certificates/relo-local-ca.crt && sudo update-ca-certificates --fresh` |
| Fedora, RHEL | `sudo cp ~/.relo/ca/ca.pem /etc/pki/ca-trust/source/anchors/relo-local-ca.crt && sudo update-ca-trust` | `sudo rm /etc/pki/ca-trust/source/anchors/relo-local-ca.crt && sudo update-ca-trust` |
| Arch (p11-kit) | `sudo trust anchor --store ~/.relo/ca/ca.pem` | `sudo trust anchor --remove ~/.relo/ca/ca.pem` |

Check that the entry is there:

```sh
sudo trust list --filter=ca-anchors | grep "Relo Local CA"   # p11-kit systems
openssl x509 -in /usr/local/share/ca-certificates/relo-local-ca.crt -noout -fingerprint -sha256  # Debian/Ubuntu
openssl x509 -in /etc/pki/ca-trust/source/anchors/relo-local-ca.crt -noout -fingerprint -sha256  # Fedora/RHEL
```

On Fedora/RHEL, verify against the bundle generated by `update-ca-trust`:

```sh
openssl verify -CAfile /etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem ~/.relo/ca/ca.pem
```

The result should end in `OK`. The compatibility path `/etc/pki/tls/certs/ca-bundle.crt`
may be absent; Relo reads the extracted bundle directly and needs no compatibility symlink.

## Let your coding agent do it

Route Cowork's **Do it yourself** panel has a **Copy a prompt for your coding agent** button. It copies a prompt that
already contains the file path, the fingerprint to verify and the **system-wide** commands for your system. It tells
the agent to verify the fingerprint first, trust only that file, ask you before running anything that needs
administrator rights, and report what it saw. Paste it into the agent you use. Read the commands before you approve
them.

The Desktop picker's panel gives you the user store commands and a **Copy** button instead: those need no
administrator, so there is nothing for the agent to ask you about.

## After you install it by hand

Press **Check again** in the console. It asks the system where its trust stands and changes nothing at all: it installs
no certificate and turns no switch on. Once Relo sees the certificate:

- **Desktop picker**: press **Turn on the picker**, then quit Claude Desktop completely and open it again.
- **Route Cowork**: turn Cowork routing on, then quit Claude Desktop completely and start a new Cowork session, because
  Cowork's virtual machine copies the system's trust when it starts.

## Remove it

Use **Remove trust** (desktop picker) or **Remove system-wide trust** (Route Cowork) in the console, or the removal
commands above. After removing it, `dump-trust-settings` (macOS), `certutil -store Root` (Windows) or the Linux check
should no longer list **Relo Local CA**.
