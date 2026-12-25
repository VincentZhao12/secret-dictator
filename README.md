# Secret Dictator

Create a multiplayer room or choose **Play with 4 bots** for a five-seat game with server-controlled opponents. Both modes run without a model provider.

## Local AI arena

Install Go 1.23.4 or later, Node.js 22.18 or later, npm and Make. From the repository root, run

```sh
(cd web && npm ci)
make -C backend arena
```

Open [the local arena](http://127.0.0.1:8081/arena) in the browser you want to use for the game. Choose **Continue with ChatGPT**, select **Watch 5 AIs** or **Play with 4 AIs**, and choose the cast and models.

- AI moves send the acting seat’s observations, memory and public history to the selected model. Full games may exceed 200 requests. Use the request limit to bound usage. An optional AI recap uses one more request within that limit.
- Leave the tab open for autoplay. Refreshing pauses play. The server holds one game and the sign-in session in memory. Restarting ends both.
- After the reveal, open **Report** for the story, awards, votes, deals and transcript. **Agent debugger** shows each committed AI move and the input it received. Recaps use revealed game records and dialogue. Awards use the recorded game locally.
- Saved reports and traces include private game information. They stay in this browser under the local origin. Use **Clear reports** in **Saved reports** to remove them. Disconnecting ChatGPT leaves the reports intact.

## Standard server

After installing web dependencies, run `make -C backend dev` and open [the game](http://localhost:8080). The Fly deployment serves this game. ChatGPT sign-in and agent play run on the separate loopback listener enabled by the arena target. The production server ignores `LOCAL_ARENA`.

## Checks

```sh
(cd backend && go test -race ./... && go vet ./...)
(cd web && node --test tests/*.test.mjs && npm run build)
```
