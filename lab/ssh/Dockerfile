FROM debian:bookworm-slim
RUN apt-get update && \
    apt-get install -y --no-install-recommends openssh-server && \
    rm -rf /var/lib/apt/lists/* && \
    rm -f /etc/ssh/ssh_host_*_key* && \
    useradd --create-home --shell /bin/sh lab && passwd -d lab
COPY sshd_config /etc/ssh/sshd_config
COPY entrypoint.sh /usr/local/bin/start-sshd
ENTRYPOINT ["/bin/sh", "/usr/local/bin/start-sshd"]
