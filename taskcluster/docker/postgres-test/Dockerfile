ARG DOCKER_IMAGE_PARENT
FROM $DOCKER_IMAGE_PARENT
VOLUME /builds/worker/checkouts

ENV TEST_DB_URL=postgresql://postgres@localhost/postgres
RUN apt-get update && \
    apt-get install -y --no-install-recommends curl gnupg && \
    install -d /usr/share/postgresql-common/pgdg && \
    curl -o /usr/share/postgresql-common/pgdg/apt.postgresql.org.asc --fail https://www.postgresql.org/media/keys/ACCC4CF8.asc && \
    . /etc/os-release && \
    sh -c "echo 'deb [signed-by=/usr/share/postgresql-common/pgdg/apt.postgresql.org.asc] https://apt.postgresql.org/pub/repos/apt $VERSION_CODENAME-pgdg main' > /etc/apt/sources.list.d/pgdg.list" && \
    apt-get update && \
    apt-get install -y --no-install-recommends postgresql-15 locales procps && \
    rm -rf /var/lib/apt/lists/* && \
    localedef -i en_US -c -f UTF-8 -A /usr/share/locale/locale.alias en_US.UTF-8 && \
    # drop and re-create the default cluster with the appropriate locale
    pg_dropcluster 15 main && \
    pg_createcluster 15 main --lc-collate=en_US.UTF8 --lc-ctype=en_US.UTF8 && \
    # allow postgres to connect locally with no auth -- this is for testing!
    echo 'local all all trust' > /etc/postgresql/15/main/pg_hba.conf && \
    echo 'host all all 127.0.0.1/32 trust' >> /etc/postgresql/15/main/pg_hba.conf && \
    echo 'host all all ::1/128 trust' >> /etc/postgresql/15/main/pg_hba.conf && \
    printf '%s\n' 'fsync = off' 'full_page_writes = off' 'synchronous_commit = off' \
      >> /etc/postgresql/15/main/postgresql.conf

COPY entrypoint.sh /usr/local/bin/entrypoint.sh
# CI-only image: tasks run as root, which the entrypoint needs to start Postgres.
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]

CMD ["/bin/bash", "--login"]
