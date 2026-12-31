# Contributing

[Deutsch](CONTRIBUTING.md) · **English**

Great that you want to help. GPUSquad is young and has only run on a single server so far. You do not need to write code to contribute.

## What helps most right now

- **Reports from other hardware.** "It works" is valuable news too. There is a template for it.
- **Trying Debian and Fedora.** The installation there is untested.
- **Pointing out confusing text**, in the interface or in the guides.
- **Reporting bugs** that can be reproduced.

## Reporting a bug

Please include:

1. what you did, what happened and what you expected
2. version (`kiserver version`), Linux distribution and kernel (`uname -r`)
3. cards, driver and how they are connected
4. model, quantisation and the settings used for loading
5. which engine, meaning which llama.cpp version, modified or not
6. the relevant lines from the log, see [Troubleshooting](docs/en/troubleshooting.md)

**Remove everything private first:** host names, user names, addresses, keys, codes and conversations.

A security hole does **not** belong in a public issue. See [SECURITY.en.md](SECURITY.en.md).

## Contributing measurements

A number without its setup helps nobody. Please name the model and quantisation, all cards, conversation length, guessing ahead, the engine, the number of runs and the date. Measure more than once, and also write down what got slower.

## Working on the code

You need Go 1.27 and Node 26. One command builds and checks everything:

```bash
go run ./tools/check
./bin/kiserver -simulate five
```

With `-simulate` you do not need a graphics card. Other options are `none`, `one`, `six`, `eight`, `lost` (one card failed) and `net` (one card in the home network).

To find your way around: [Architecture](ARCHITEKTUR.md) and [Where do I change what?](docs/WO-AENDERE-ICH-WAS.md), both in German.

### Rules

- `go run ./tools/check` has to pass.
- Discuss larger changes in an issue first. It saves you work that might not fit in the end.
- One pull request changes one thing.
- New functions are modules that can be switched off. Answer [Modul oder Kern?](docs/MODUL-ODER-KERN.md) first (in German).
- Names and comments in the code are English. Text for people goes into `de.json` **and** `en.json`.
- If you change the API, change [SCHNITTSTELLE.md](docs/SCHNITTSTELLE.md) first.
- A new package needs a good reason, a permitted licence and an entry in [ABHAENGIGKEITEN.md](docs/ABHAENGIGKEITEN.md).
- New behaviour gets a test where that makes sense.
- If a reading is missing, the interface says so and never shows a zero.
- Git and agents only run in the sandbox. That boundary does not get weakened.
- Guides exist in German and English. If you only speak one of them, just say so.
- Be honest about what you have tested and what you have not.
- Using AI is fine. You have to understand the code and stand behind it.

Commit messages are short and in English.

## Licence

GPUSquad is licensed under the [AGPL-3.0](LICENSE). By opening a pull request you offer your contribution under the same licence. Only include code from others if its licence is compatible, and name the source.

## Tone

Be friendly and stick to the matter. Beginner questions are welcome.
