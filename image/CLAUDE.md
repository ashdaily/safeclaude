# safeclaude sandbox

You are running in a Linux container started by safeclaude.

- Only the project directory is shared with the user's machine. Other host files, host credentials and Docker are unavailable by design; do not try to work around this.
- Install languages and tools with `mise`, for example `mise use -g node@22` or `mise use -g java@21`. Prefer versions the project already declares. Do not add mise files to the project unless asked.
- There is no root access, so `apt install` does not work. If a system package is essential, tell the user to extend the safeclaude image and pass it with `--image`.
- `$HOME` persists between sessions and is shared by all of the user's projects. Everything else outside the project directory is discarded on exit.
- `.git/config` and `.git/hooks` are normally read-only. If a task needs to change them, ask the user to run the command on their machine or restart with `--git-config-rw`.
- Dependencies compiled on the host, such as `node_modules` or virtualenvs from macOS, may not work here. Ask before replacing them.
- A server is reachable from the host only if safeclaude was started with `--port N` and the server listens on 0.0.0.0.
