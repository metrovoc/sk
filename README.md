# sk

Thin Slack API proxy CLI. Authenticates with browser session tokens (xoxc + xoxd) — no Slack App installation required.

## Install

```bash
go install github.com/metrovoc/sk@latest
```

## Usage

### Auth

```bash
sk auth login --browser chrome  # open Slack and capture credentials automatically
sk auth login                   # manually enter xoxc token + xoxd cookie
sk auth status   # verify credentials
sk auth logout   # delete stored credentials
```

### API

Transparent passthrough to any [Slack Web API](https://api.slack.com/methods) method:

```bash
sk api conversations.list --types public_channel,private_channel
sk api conversations.history --channel C0123ABCD
sk api conversations.replies --channel C0123ABCD --ts 1234567890.123456
sk api search.messages --query "from:@alice important"
sk api users.info --user U0123ABCD
```

Flags:

| Flag | Description |
|---|---|
| `--limit N` | Cap total items returned across all pages |
| `--no-paginate` | Return single page only |
| `--jq <expr>` | Filter output with jq expression |
| `--raw` | Disable pretty printing |

### Download

Download Slack-hosted files with auth:

```bash
sk download "https://files.slack.com/files-pri/T0123/file.pdf"
sk download "https://files.slack.com/files-pri/T0123/file.pdf" -o ~/papers/
```

## How auth works

`sk` uses a Slack browser session — no app installation or admin approval required.

The browser-assisted flow opens Slack in a persistent Chrome profile managed by `sk`. Sign in and open your workspace in the original Slack tab. If single sign-on opens a second tab, finish signing in there and reopen the workspace in the original tab. Once Slack finishes loading, `sk` captures the session automatically, validates each detected workspace, and prompts you to choose only when more than one workspace is available:

```bash
sk auth login --browser chrome
```

Named accounts use isolated browser profiles under `~/.sk/browser/chrome/accounts/<account>`, preventing one workspace login from replacing another. Logins without `-a` or `SK_ACCOUNT` keep using `~/.sk/browser/chrome`. The default login timeout is five minutes and can be changed with `--browser-timeout`.

After a successful login, sk remembers the workspace address returned by Slack. Refresh a named account with `sk -a work auth login --browser chrome`. For a first login or an account saved by an older version, add `--workspace-url https://your-workspace.slack.com` to open its sign-in page directly.

For manual login:

1. Open Slack in browser → DevTools (F12)
2. Network tab → find any API request → copy `token` value (`xoxc-...`)
3. Application tab → Cookies → copy `d` value (`xoxd-...`) and, if present, `dbd`

Credentials are stored in `~/.sk/accounts/*.json` and the active account is tracked in `~/.sk/current` (mode 0600; directory mode 0700).
