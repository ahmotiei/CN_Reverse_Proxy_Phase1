#!/bin/sh
set -eu
umask 077
mkdir -p /run/sshd /var/lib/lab-ssh
mkdir -p /etc/ssh/lab
chmod 0755 /etc/ssh/lab /run/sshd

if [ ! -s /var/lib/lab-ssh/host_ed25519 ]; then
    ssh-keygen -q -t ed25519 -N '' -f /var/lib/lab-ssh/host_ed25519
fi
if [ ! -s /lab-keys/id_ed25519 ]; then
    ssh-keygen -q -t ed25519 -N '' -f /lab-keys/id_ed25519
fi

ssh-keygen -y -f /lab-keys/id_ed25519 > /etc/ssh/lab/authorized_keys
chmod 0644 /etc/ssh/lab/authorized_keys
printf 'ssh-backend %s\n' "$(ssh-keygen -y -f /var/lib/lab-ssh/host_ed25519)" > /lab-keys/known_hosts.tmp
mv -f /lab-keys/known_hosts.tmp /lab-keys/known_hosts

exec /usr/sbin/sshd -D -e -f /etc/ssh/sshd_config
