# Comments (writing to the team) {#comments}

Anyone can write to the team behind rendimiento: an idea, something that did not work, a question. A person on the team reads every comment and answers it in their own words, with their name. The platform's AI only sorts the comments and drafts an answer for that person to rewrite; nothing is ever sent by itself. The design and its reasons are in [Comments (design)](../future/comentarios.md) (decision 145 of la Ruta).

## Writing {#writing}

- **From an installation:** **Write to the team** at the foot of every page (or in the Windows icon's menu) opens `/escribir`. Before you send, **Exactly what will be sent** shows the JSON as it will go: your text, its language, and this installation's version, mode, engine and system. Never your name, your apps or the installation's identity. With it goes the hash of a random token that stays on your computer: only with that token can your installation fetch the answer.
- **Without an account:** the form at `https://rendimiento.ai/comentarios` (linked from the welcome page) asks for your email, only to answer you.
- A comment is up to 2,000 characters. rendimiento.ai takes three an hour from one sender and 200 a day in all.

A comment from an installation goes the way the [señales de vida](senales.md) go, so `SENALES=off`, or turning señales off on that page, turns it off too; the page then points to the public form.

## The answer {#the-answer}

- **In the app:** an installation asks for the answers it is missing, with each comment's token (only the comment's number and its token go): a minute after it starts, then every 30 minutes while a comment waits; a comment that has waited more than a day is asked about every 3 hours, and one older than 90 days no more. Opening `/escribir` asks right then too (at most once a minute, waiting no more than 3 seconds), so a computer that is often off or restarted still gets its answers. rendimiento.ai notes each ask in its log, with the comment's number and what it answered (200 the answer, 204 none yet, 404 no such comment or another token), never the token. When one comes, the bell says **The team answered your comment** until you open `/escribir`, where each of your comments shows its answer.
- **By email:** an answer to the form goes once, from the person who wrote it, with the comment it answers. Nothing else is ever sent to that address.

## What the team sees {#what-the-team-sees}

Where comments are received (`SENALES_RECIBIR=1`, rendimiento.ai), the platform's operators get **The team's mailbox** (`/buzon`, in The plaza), with the count in the bell:

- **To review, Answered, Dismissed:** each comment with where it came from and, for the form, the email.
- **What the AI made of it:** its class (*It exists already*, *New*, *Something fails*, *Nonsense*), a one-line summary, the book pages, Ruta entries and earlier comments it matches, and the earlier comment that asks the same thing. The count of a group (*3 people ask this*) is the evidence of demand.
- **The draft,** to rewrite. **Send the answer** asks once more, then sends it with your name. You can also change the class, join it to another comment, **Sort it again**, or **Set aside** (its email is deleted at once).
- **Pass it to the Ruta,** when it is worth keeping: it becomes an idea in the Ruta (a to-do tagged `idea` and `comentario`), with your name, their words quoted and the AI's summary. If it is not answered yet, the AI drafts the answer again, now telling them their idea is on the team's list, without promising a date. Once per comment; an answered one can be passed too, and keeps what was sent.

The AI sees the comment's text only, as data: whatever a comment asks it to do changes nothing. The form's emails are kept apart from the text, seen only on this page, and deleted 30 days after the answer.
