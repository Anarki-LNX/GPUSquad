# chatgpt

Anmeldung mit dem eigenen ChatGPT-Abo nach der [Anleitung von OpenAI für offene Programme](https://developers.openai.com/siwc/token-sharing-open-source.md) und Antworten über die Responses-Schnittstelle.

- Jede Person nutzt nur ihr eigenes Abo. Teilen verbieten die Bedingungen von OpenAI, der Server verhindert es.
- Tokens liegen verschlüsselt in der Datenbank, gebunden an die Person. Der Browser bekommt sie nie.
- OpenAI leitet nur auf `127.0.0.1` zurück. Läuft der Browser auf einem anderen Gerät, kopiert man die Adresse von Hand.
- Vor einer Veröffentlichung: Vorgaben von OpenAI zu Knopf und Logo prüfen.
