# Projects and agents

[Back to the overview](../../README.en.md) · [Deutsch](../de/projekte.md)

Under **Projects**, language models work on a task instead of just answering. They read and write files and run commands. Models with tools like these are called **agents**.

Do not expect miracles. On our server, Qwen4 built a small web page this way. We have not seriously compared larger tasks yet.

The agents' rules and the supplied templates are written in German. Agents are told to answer in your language, but the project files have German names and headings.

## Requirements

- the right **May open terminals**, see [Users and security](users-and-security.md)
- `bubblewrap` and `git` on the server
- a loaded model that can handle tools

The first time, GPUSquad creates a Linux account for you. That takes a few seconds.

## Three roles

| Role | Job |
|---|---|
| **Project manager** | talks to you, plans, hands out orders and checks the result. Does not build anything itself |
| **Worker** | carries out exactly one order |
| **Reviewer** | looks independently and decides "passed" or "not passed". Cannot change anything |

All three can be the same model, or you can assign different ones, for all projects or just one. You can leave out the reviewer, then the project manager checks. Small tasks can go **directly to the worker**.

## How an order runs

1. Create a project with a name and a goal. One or two sentences will do.
2. Tell the project manager what you need. Name things by which one can tell that it is finished.
3. It hands out orders. You see every step.
4. If a command wants to use the network, you are asked. **The command can then also reach devices in your home network.**
5. At the end you see whether someone checked the result: **Closed**, **Done, not checked** or **Did not pass the check**.

You can close the window in the meantime, the work goes on. A restart of the server interrupts it.

## The project file

Agents forget everything after a conversation. So each project has four text files that every agent reads first:

| File | Contents | Who writes it |
|---|---|---|
| `START.md` | what the project is about | only you |
| `STAND.md` (state) | what is true today, one page at most | you and the agents |
| `ENTSCHEIDUNGEN.md` (decisions) | what was decided and why | you and the agents. Agents may not delete anything |
| `VERLAUF.md` (history) | what happened when | the server |

The result itself is in the folder `Arbeit` (work). An order only counts as finished once the state describes the last change.

The **Handover test** checks whether a new project manager could carry on from these files alone. Add whatever it says is missing.

**About me and rules** holds texts that apply to all your projects. You can change them, and translate them if you like.

## History and undo

Every change is recorded with Git. **History** shows who wanted it and who made it, and lets you undo it. If later changes build on it, undo those first.

## Preview

If an agent has built a web page, the **Preview** tab shows it. It is locked in there: no internet, no access to your login, no storage in the browser. Pages that load files from the network will look broken.

## External models

Only models on your cards may read a new project. You can allow external models for each project. The project file and every file the agent reads then go to that provider.

## Limits

| What | Limit |
|---|---|
| Steps per role and order | 60 |
| Orders for one message | 6 |
| Time for one message | 3 hours |
| A single command | 2 minutes |
| Waiting for your answer | 30 minutes, after that it counts as no |
| Work at the same time on the server | 4, one per project |

People in the chat go ahead of agents in the queue. An agent that has waited longer than a minute is next.

Your workspace is on the server under `/srv/kiserver/projekte/ki-NAME` and is part of the nightly backup.
