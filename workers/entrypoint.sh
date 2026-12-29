#! /bin/sh

if grep -Fxq '127.0.1.1 taskcluster' /etc/hosts; then
  echo '127.0.1.1 taskcluster' >> /etc/hosts
fi

run_standalone() {
  echo "Running standalone worker"
  if [ ! -f /etc/generic-worker/config.json ]
  then
    echo "No /etc/generic-worker/config.json found, please create one"
    echo "Example config.json:"
    echo "{"
    echo '  "accessToken": "---access--token---",'
    echo '  "clientId": "---client-id----",'
    echo '  "signingKeysDir": "/etc/generic-worker/signing-keys",'
    echo '  "headlessTasks": true,'
    echo '  "livelogExecutable": "/usr/local/bin/livelog",'
    echo '  "publicIP": "127.1.2.3",'
    echo '  "requiredDiskSpaceMegabytes": 512,'
    echo '  "rootURL": "https://taskcluster.url/",'
    echo '  "taskclusterProxyExecutable": "/usr/local/bin/taskcluster-proxy",'
    echo '  "workerId": "workerId",'
    echo '  "workerType": "workerType"'
    echo "}"
    exit 2
  fi

  # Copy the bind-mounted config into the container and chmod it to 0600
  # before handing it to generic-worker, which refuses to start if others can
  # read it. The copy avoids a chmod of the host-side file via the bind mount.
  worker_config=/run/config.json
  cp /etc/generic-worker/config.json "${worker_config}"
  chmod 0600 "${worker_config}"

  generic-worker --version
  generic-worker run --config "${worker_config}"
}

run_static() {
  echo "Running static worker"
  if [ ! -f /etc/generic-worker/worker-runner.json ]
  then
    echo "No /etc/generic-worker/worker-runner.json found, please create one"
    echo "Example worker-runner.json:"
    echo '{'
    echo '  "worker": {'
    echo '    "implementation": "generic-worker",'
    echo '    "path": "/usr/local/bin/generic-worker",'
    echo '    "configPath": "/etc/generic-worker/config-worker-runner.yml"'
    echo '  },'
    echo '  "provider": {'
    echo '    "providerID": "static",'
    echo '    "providerType": "static",'
    echo '    "rootURL": "http://taskcluster/",'
    echo '    "staticSecret": "---static-secret---",'
    echo '    "workerGroup": "local",'
    echo '    "workerID": "vm-1",'
    echo '    "workerNodeType": "generic-worker",'
    echo '    "workerPoolID": "docker-compose/generic-worker"'
    echo '  },'
    echo '  "workerConfig": {'
    echo '    "livelogExecutable": "/usr/local/bin/livelog",'
    echo '    "taskclusterProxyExecutable": "/usr/local/bin/taskcluster-proxy",'
    echo '    "signingKeysDir": "/etc/generic-worker/signing-keys",'
    echo '    "headlessTasks": true',
    echo '    "requiredDiskSpaceMegabytes": 512'
    echo '  }'
    echo '}'
    exit 2
  fi

  # # this is for local development/testing purposes only
  # worker pool is provisioned by tc-admin locally

  # echo "Ensure worker is created"
  echo '{"expires": "2033-01-01 12:12:12", "providerInfo": { "staticSecret": "NMd5YFgrZZHmAejHUNhNWKcEtfRwtHeME6wdESMf798V"}}' | \
    taskcluster api workerManager createWorker docker-compose/generic-worker local vm-1

  # Copy the bind-mounted config into the container and chmod it to 0600
  # before handing it to worker-runner. Without the copy, worker-runner's
  # auto-tightening would chmod the host-side file via the bind mount.
  runner_config=/run/worker-runner.json
  cp /etc/generic-worker/worker-runner.json "${runner_config}"
  chmod 0600 "${runner_config}"

  start-worker "${runner_config}"
}

case "${1}" in
static) run_static;;
standalone) run_standalone;;
*) run_standalone;;
esac
