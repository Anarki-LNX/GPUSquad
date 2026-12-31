# Users and security

[Back to the overview](../../README.en.md) · [Deutsch](../de/benutzer-und-sicherheit.md)

GPUSquad is made for a home network where you know the people. **Do not expose it to the open internet**, not even through port forwarding in your router. No security company has audited it.

## Who may do what?

| | User | with the terminal right | Admin |
|---|---|---|---|
| Chat, team, own pictures | yes | yes | yes |
| Load and measure models | yes | yes | yes |
| Unload own models, cancel own jobs | yes | yes | yes |
| Unload models of others | no | no | yes |
| Keys for own programs | yes | yes | yes |
| Connect own ChatGPT plan | yes | yes | yes |
| Terminals and projects | no | yes | only with this right |
| Download and delete models | no | no | yes |
| Providers, network cards, fans, users, restart, log | no | no | yes |

You add people under **Settings, Users**. Whoever may open terminals can run commands on the server. Give this right only to people you trust.

Everyone sees what the cards are doing and which models are loaded. In the interface, conversations and pictures are visible only to their owner. **Whoever is root on the server can reach everything.** Conversations are stored unencrypted in the database.

## Signing in

- Passwords need at least 12 characters. Only a hash (Argon2id) is stored.
- After five wrong attempts there is a pause, and it keeps getting longer.
- You stay signed in until you sign out, your password or rights change, or you have been away for 400 days. So sign out on devices that are not yours.
- A new password ends all sessions and deletes that person's program keys.

Forgot a password? On the server:

```bash
sudo kiserver reset-password NAME
```

## Linux accounts

Terminals and projects never run under the server's account. Each person gets a separate Linux account called `ki-NAME`, without special rights. It is created when an admin grants the terminal right. For the very first account, press **Create**. On the server, `sudo kiserver person NAME` does the same.

An admin can additionally open terminals with their **real** Linux account. This can only be allowed on the server itself, never through the interface:

```bash
sudo kiserver person-system NAME ACCOUNT
sudo kiserver person-system NAME -        # switch it off again
```

Think twice about this. Anyone who takes over your login can then reach your files. `sudo` still asks for the password. If another admin sets a new password for you, the permission ends.

## Separate services

| Service | Job | Restriction |
|---|---|---|
| `kiserver` | interface, login, chat | no direct access to the cards |
| `kiserver-motor` | runs language models | no network, sees neither database nor projects |
| `kiserver-bilder` | generates pictures | like the engine |
| `kiserver-modul-sprache` | listens and speaks, optional | throwaway account, no network, of all devices only graphics cards for computing, sees no data |
| `kiserver-karten` | connections to cards in the home network | sees no data |
| `kiserver-luefter` | sets fans, keeps the processor awake | runs as root, no network, reads only card numbers and percentages |
| `kiserver-person@…` | one person's terminals and projects | runs under their Linux account |
| `kiserver-suche` | web search, optional | answers only on the server, cannot reach the home network except for the name server |

## Agents

Agents and Git run in a sandbox. They see the system read-only, only this one project, and no network.

If a command needs the network, the interface shows you the whole command and waits for your yes. It counts for that one action only.

> **Careful:** a command that was allowed to use the network can also reach devices in your home network. Read it closely before you agree. We want to change this.

## What leaves your house?

| When | What goes where? |
|---|---|
| Searching or downloading a model | search word and file name to huggingface.co |
| Chat with "Internet on" | search words to search engines, requests to the pages being read |
| External model chosen | the whole conversation to the provider |
| Project with external models allowed | the project's texts to the provider |
| Picture described by an external model | your picture request to the provider |

With a local model and "Internet off", the chat stays on your server and the cards you have connected. The chat never picks an external model by itself.

The page reader opens no addresses in your home network. Text from web pages is given to the model as material, not as instructions. Even so, a malicious page influencing a model cannot be ruled out completely.

## Keys and certificate

- API keys of providers are stored encrypted in the database. The key for that is tied to this machine.
- The server issues its own certificate. It is valid only for private addresses and names in the home network. Even if someone steals it, they cannot use it to imitate a website on the internet.
- Compare the fingerprint during setup. It is the only way to know that the certificate really comes from your server.

## Log

Under **Logs**, admins see who signed in, loaded models or changed rights. The entries are chained together, so later changes are noticed:

```bash
sudo kiserver check-log
```

Someone with root access could still recalculate everything.

## Found a hole?

Please do not report it in public. [SECURITY.en.md](../../SECURITY.en.md) tells you how.
