# Speaking

With the **Voice** module you talk to your models instead of typing: click, say a sentence, hear the answer. What was understood and what is answered is also shown as text.

**Status:** first stage, not yet tried as a whole on real hardware. The voice can answer, but it cannot do things for you or look on the internet.

## What you need

| | |
|---|---|
| Disk space | about 3.5 GB, 2.6 GB to download |
| Memory | about 1 GB while somebody is speaking |
| Graphics memory | about 3.5 GB on **one** card in the server |
| Browser | a current one, over **https** with a trusted certificate. Without that no browser allows the microphone, see [Installation](installation.md) |

If no card is free, the page says so. GPUSquad never unloads a model for the voice by itself. The other way round, the voice makes room when somebody loads a model and nobody is speaking.

## Setting it up

On the server, first with your normal account:

```bash
kiserver modul sammeln sprache ~/voice-files
sudo kiserver modul einrichten sprache ~/voice-files
```

The first command downloads five files and compares their checksums. If you already have some of them, add their folders at the end and they are taken from there. The second one checks everything again, sets up the service. After that you can delete the folder.

Then switch the module on in the settings under **Modules**. If the page was already open, reload it once.

`sudo kiserver modul entfernen sprache` removes it again. The conversations stay as chats.

## Using it

1. Choose model and language at the top. Wolfgang speaks German, Rupert speaks English. Both voices are artificial.
2. Click **Speak** and say your sentence. One second of silence ends it, or you click **Done**. It stops after 60 seconds.
3. **Stop** or the Escape key ends everything at once.

The first sentence takes longer because the programs have to start. After five quiet minutes they give card and memory back. Just opening the page starts nothing.

## What happens with your words

- The microphone is only on between your click and the end of the sentence. Others in the room may be heard too.
- Sound stays in memory and is never stored. The log of the server only contains duration, loudness and length of the text.
- The conversation is stored as a normal chat. You can continue and delete it there.
- If you choose an external model, the **text** goes to that provider. Listening and speaking still only happen here.

## When something does not work

- **"Your browser does not allow the microphone":** Allow it with the symbol next to the address.
- **"I understood no words":** Speak closer to the microphone. Loud fans get in the way.
- **"Listening or speaking has failed":** The reason is in `sudo journalctl -u kiserver-modul-sprache`.

## What it is made of

[sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) (Apache-2.0) recognizes speech with [Parakeet TDT 0.6B v3](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3) by **NVIDIA**, licence [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), converted and made smaller. [llama.cpp](https://github.com/ggml-org/llama.cpp) (MIT) speaks with [ZONOS3-Mini](https://huggingface.co/Zyphra/ZONOS3-Mini) by Zyphra (Apache-2.0).
