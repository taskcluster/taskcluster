#!/bin/bash

python_dirs="taskcluster/src taskcluster/test"  # Later we can add #clients/client-py/taskcluster clients/client-py/test" if we make them work the same

uvx flake8==7.4.1 $python_dirs
