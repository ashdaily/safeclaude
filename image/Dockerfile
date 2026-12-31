FROM debian:trixie-slim

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      bash bzip2 build-essential ca-certificates cmake curl file gh git git-lfs gnupg \
      jq less libbz2-dev libffi-dev liblzma-dev libreadline-dev libsqlite3-dev \
      libssl-dev libyaml-dev openssh-client pkg-config procps python3 python3-pip \
      python3-venv ripgrep tzdata unzip vim-tiny xz-utils zip zlib1g-dev zstd \
 && install -d -m 0755 /etc/apt/keyrings \
 && curl -fsSL https://mise.jdx.dev/gpg-key.pub | gpg --dearmor -o /etc/apt/keyrings/mise.gpg \
 && echo "deb [signed-by=/etc/apt/keyrings/mise.gpg] https://mise.jdx.dev/deb stable main" > /etc/apt/sources.list.d/mise.list \
 && apt-get update \
 && apt-get install -y --no-install-recommends mise \
 && rm -rf /var/lib/apt/lists/* \
 && git config --system --add safe.directory '*'

# The container runs as the host user's uid, which is unknown at build time.
# The entrypoint adds a passwd entry for it, and a new volume copies this
# directory's mode. Neither grants anything: the container has no capabilities
# and no-new-privileges disables setuid programs.
RUN chmod 0666 /etc/passwd && install -d -m 0777 /safeclaude/home

ENV HOME=/safeclaude/home \
    CLAUDE_CONFIG_DIR=/safeclaude/home/.claude \
    DISABLE_AUTOUPDATER=1 \
    LANG=C.UTF-8 \
    SHELL=/bin/bash \
    PATH=/safeclaude/home/.local/bin:/safeclaude/home/.local/share/mise/shims:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

# Login shells reset PATH from /etc/profile.
RUN echo "export PATH=$PATH" > /etc/profile.d/safeclaude.sh

COPY CLAUDE.md /etc/claude-code/CLAUDE.md
COPY --chmod=0755 entrypoint.sh /safeclaude/entrypoint.sh

ENTRYPOINT ["/safeclaude/entrypoint.sh"]
CMD ["claude"]
