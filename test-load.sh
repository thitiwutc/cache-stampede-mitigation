#/bin/sh

APPROACH=$1

if [ -z $APPROACH ]; then
    echo "missing approach"
    exit 1
fi

# Flush Redis DB
go run ./cmd/clean-redis/

# Spawn orchestrator and processes
go build -o ./bin/orch ./cmd/orch/
./bin/orch $APPROACH &

ORCH_PID=$!
sleep 3s

# Run load testing script
k6 run ./k6/script.js

# Terminate server
echo "ORCH_PID=$ORCH_PID"
kill $ORCH_PID
sleep 3
