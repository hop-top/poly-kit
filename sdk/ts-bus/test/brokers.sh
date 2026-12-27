#!/usr/bin/env bash
# Two throwaway Kafka brokers (KRaft) in Docker for the broker tests.
#
#   brokers.sh up     start them
#   brokers.sh env    print the variables the tests read
#   brokers.sh down   remove containers, their volumes, network and keys
#
# kit-ts-bus-1 (broker and controller): plaintext on 127.0.0.1:39192, SASL over
# TLS on localhost:39193. kit-ts-bus-2 (broker): 39292 and 39293 likewise.
set -euo pipefail

image=apache/kafka:3.9.1
net=kit-ts-bus
one=kit-ts-bus-1
two=kit-ts-bus-2
dir=${KIT_BUS_KAFKA_DIR:-${TMPDIR:-/tmp}/kit-ts-bus-brokers}
password=bus-test-secret
scram='org.apache.kafka.common.security.scram.ScramLoginModule required;'

down() {
    docker rm -f -v "$one" "$two" >/dev/null 2>&1 || true
    docker network rm "$net" >/dev/null 2>&1 || true
    rm -rf "$dir"
}

certificates() {
    mkdir -p "$dir"
    (
        cd "$dir"
        openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj /CN=kit-ts-bus-ca -keyout ca.key -out ca.pem \
            -addext basicConstraints=critical,CA:TRUE 2>/dev/null
        openssl req -newkey rsa:2048 -nodes -subj /CN=localhost -keyout broker.key -out broker.csr 2>/dev/null
        printf 'subjectAltName=DNS:localhost,IP:127.0.0.1\n' >san.cnf
        openssl x509 -req -in broker.csr -CA ca.pem -CAkey ca.key -CAcreateserial -days 2 -extfile san.cnf \
            -out broker.crt 2>/dev/null
        openssl pkcs8 -topk8 -nocrypt -in broker.key -out broker.p8
        cat broker.p8 broker.crt ca.pem >broker.pem
        chmod 644 broker.pem ca.pem
    )
}

common=(
    -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@"$one":9093
    -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER
    -e KAFKA_INTER_BROKER_LISTENER_NAME=INTERNAL
    # Allowed, as by default: the bus is what must not make topics.
    -e KAFKA_AUTO_CREATE_TOPICS_ENABLE=true
    # Group positions survive the loss of the second broker.
    -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=2
    -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1
    -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1
    -e KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS=0
    -e KAFKA_HEAP_OPTS=-Xmx512m
    -e "KAFKA_SASL_ENABLED_MECHANISMS=PLAIN,SCRAM-SHA-256,SCRAM-SHA-512"
    -e "KAFKA_LISTENER_NAME_SECURE_PLAIN_SASL_JAAS_CONFIG=org.apache.kafka.common.security.plain.PlainLoginModule required user_bus=\"$password\";"
    -e "KAFKA_LISTENER_NAME_SECURE_SCRAM___SHA___256_SASL_JAAS_CONFIG=$scram"
    -e "KAFKA_LISTENER_NAME_SECURE_SCRAM___SHA___512_SASL_JAAS_CONFIG=$scram"
    -e KAFKA_SSL_CLIENT_AUTH=none
    -e KAFKA_LISTENER_NAME_SECURE_SSL_KEYSTORE_TYPE=PEM
    -e KAFKA_LISTENER_NAME_SECURE_SSL_KEYSTORE_LOCATION=/certs/broker.pem
)

up() {
    down
    certificates
    docker network create "$net" >/dev/null
    docker run -d --name "$one" --network "$net" -p 127.0.0.1:39192:39192 -p 127.0.0.1:39193:39193 \
        -v "$dir/broker.pem:/certs/broker.pem:ro" "${common[@]}" \
        -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
        -e KAFKA_LISTENERS=PLAIN://:39192,SECURE://:39193,INTERNAL://:9094,CONTROLLER://:9093 \
        -e KAFKA_ADVERTISED_LISTENERS=PLAIN://127.0.0.1:39192,SECURE://localhost:39193,INTERNAL://"$one":9094 \
        -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=PLAIN:PLAINTEXT,SECURE:SASL_SSL,INTERNAL:PLAINTEXT,CONTROLLER:PLAINTEXT \
        "$image" >/dev/null
    docker run -d --name "$two" --network "$net" -p 127.0.0.1:39292:39292 -p 127.0.0.1:39293:39293 \
        -v "$dir/broker.pem:/certs/broker.pem:ro" "${common[@]}" \
        -e KAFKA_NODE_ID=2 -e KAFKA_PROCESS_ROLES=broker \
        -e KAFKA_LISTENERS=PLAIN://:39292,SECURE://:39293,INTERNAL://:9094 \
        -e KAFKA_ADVERTISED_LISTENERS=PLAIN://127.0.0.1:39292,SECURE://localhost:39293,INTERNAL://"$two":9094 \
        -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=PLAIN:PLAINTEXT,SECURE:SASL_SSL,INTERNAL:PLAINTEXT,CONTROLLER:PLAINTEXT \
        "$image" >/dev/null

    local tools=/opt/kafka/bin brokers=0
    for _ in $(seq 1 90); do
        brokers=$(docker exec "$one" "$tools/kafka-broker-api-versions.sh" --bootstrap-server "$one":9094 2>/dev/null |
            grep -c '(id: ' || true)
        [ "$brokers" -ge 2 ] && break
        sleep 1
    done
    [ "$brokers" -ge 2 ] || {
        echo "brokers.sh: the brokers did not come up" >&2
        exit 1
    }
    for mechanism in SCRAM-SHA-256 SCRAM-SHA-512; do
        docker exec "$one" "$tools/kafka-configs.sh" --bootstrap-server "$one":9094 --alter --entity-type users \
            --entity-name bus --add-config "$mechanism=[password=$password]" >/dev/null
    done
}

env_() {
    local docker
    docker=$(command -v docker)
    cat <<EOF
export KIT_BUS_KAFKA_BROKERS=127.0.0.1:39192
export KIT_BUS_KAFKA_STOP='$docker stop -t 5 $one'
export KIT_BUS_KAFKA_START='$docker start $one'
export KIT_BUS_KAFKA_STOP2='$docker stop -t 5 $two'
export KIT_BUS_KAFKA_START2='$docker start $two'
export KIT_BUS_KAFKA_TLS_BROKERS=localhost:39193
export KIT_BUS_KAFKA_CA_FILE=$dir/ca.pem
export KIT_BUS_KAFKA_USERNAME=bus
export KIT_BUS_KAFKA_PASSWORD=$password
EOF
}

case "${1:-}" in
    up) up ;;
    env) env_ ;;
    down) down ;;
    *)
        echo "usage: $0 up|env|down" >&2
        exit 2
        ;;
esac
