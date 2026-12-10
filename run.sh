#!/usr/bin/env bash

LOG_PATH="./log/"
LOG_NAME="free5gc.log"
TODAY=$(date +"%Y%m%d_%H%M%S")
PCAP_MODE=0
N3IWF_ENABLE=0
TNGF_ENABLE=0
BSF_ENABLE=0
SCP_ENABLE=0

# cfg-generator renders config/<nf>cfg.yaml from the global config before any
# NF starts. Override the input with: GLOBAL_CONFIG=/path/to/file ./run.sh
# Refuse to start when a global value cannot reach an NF (e.g. slices absent
# from NSSF configuration) with: GLOBAL_CONFIG_STRICT=1 ./run.sh
CFG_GENERATOR="./bin/cfg-generator"
GLOBAL_CONFIG="${GLOBAL_CONFIG:-./config/global-config.yaml}"
GLOBAL_CONFIG_STRICT="${GLOBAL_CONFIG_STRICT:-0}"
CONFIG_DIR="./config"

PID_LIST=()
echo $$ > run.pid

sudo -v # cache credentials
if [ $? == 1 ] # check if credentials were successfully cached
then
    echo "[ERRO] Without root permission, you cannot run free5GC"
    exit 1
fi

if [ $# -ne 0 ]; then
    while [ $# -gt 0 ]; do
        case $1 in
            -p)
                shift
                case $1 in
                    -*)
                        continue ;;
                    *)
                        if [ "$1" != "" ];
                        then
                            LOG_PATH=$1
                        fi
                esac ;;
            -cp)
                PCAP_MODE=$((${PCAP_MODE} | 0x01))
                ;;
            -dp)
                PCAP_MODE=$((${PCAP_MODE} | 0x02))
                ;;
            -n3iwf)
                N3IWF_ENABLE=1
                ;;
            -tngf)
                TNGF_ENABLE=1
                ;;
            -bsf)
                BSF_ENABLE=1
                ;;
            -scp)
                SCP_ENABLE=1
                ;;
        esac
        shift
    done
fi

function generate_config()
{
    if [ ! -x "${CFG_GENERATOR}" ]; then
        echo "[ERRO] ${CFG_GENERATOR} not found; build it with: make cfg-generator"
        return 1
    fi
    if [ ! -f "${GLOBAL_CONFIG}" ]; then
        echo "[ERRO] Global config ${GLOBAL_CONFIG} not found"
        return 1
    fi
    local strict_flag=()
    if [ "${GLOBAL_CONFIG_STRICT}" = "1" ]; then
        strict_flag=(--strict)
    fi
    echo "Generating NF configs from ${GLOBAL_CONFIG} into ${CONFIG_DIR}..."
    "${CFG_GENERATOR}" -i "${GLOBAL_CONFIG}" -o "${CONFIG_DIR}" "${strict_flag[@]}"
}

# Generate configs before anything is started; on failure no NF runs and the
# generator's exit code is returned (1 input, 2 global, 3 adapter,
# 4 NF validation, 5 publish, 6 global value not applied with
# GLOBAL_CONFIG_STRICT=1).
generate_config
GENERATE_RC=$?
if [ ${GENERATE_RC} -ne 0 ]; then
    echo "[ERRO] Config generation failed (exit code ${GENERATE_RC}); free5GC not started"
    rm -f run.pid
    exit ${GENERATE_RC}
fi

function terminate()
{
    rm run.pid
    sudo rm -f /tmp/config.json # CHF ChargingGatway FTP config
    echo "Receive SIGINT, terminating..."
    if [ $N3IWF_ENABLE -ne 0 ] || [ $TNGF_ENABLE -ne 0 ]; then
        sudo ip xfrm state > ${LOG_PATH}NWu_SA_state.log
        sudo ip xfrm state flush
        sudo ip xfrm policy flush
        sudo ip link del ipsec0
        XFRMI_LIST=($(ip link | grep xfrmi | awk -F'[:,@]' '{print $2}'))
        for XFRMI_IF in "${XFRMI_LIST[@]}"
        do
            sudo ip link del $XFRMI_IF
        done
    fi
    
    echo Terminate PID_LIST = ${PID_LIST[@]}
    wait ${PID_LIST[@]}
    echo The free5GC terminated successfully!
    exit 0
}

trap terminate SIGINT

LOG_PATH=${LOG_PATH%/}"/"${TODAY}"/"
echo "log path: $LOG_PATH"

if [ ! -d ${LOG_PATH} ]; then
    mkdir -p ${LOG_PATH}
fi

if [ $PCAP_MODE -ne 0 ]; then
    PCAP=${LOG_PATH}free5gc.pcap
    case $PCAP_MODE in
        1)  # -cp
            if [ $N3IWF_ENABLE -ne 0 ]; then
                sudo tcpdump -i any 'sctp port 38412 || tcp port 8000 || udp port 8805 || udp port 500 || udp port 4500' -w ${PCAP} &
            else
                sudo tcpdump -i any 'sctp port 38412 || tcp port 8000 || udp port 8805' -w ${PCAP} &
            fi
            ;;
        2)  # -dp
            if [ $N3IWF_ENABLE -ne 0 ]; then
                sudo tcpdump -i any 'udp port 2152 || ip proto 50' -w ${PCAP} &
            else
                sudo tcpdump -i any 'udp port 2152' -w ${PCAP} &
            fi
            ;;
        3)  # include -cp -dp
            if [ $N3IWF_ENABLE -ne 0 ]; then
                sudo tcpdump -i any 'sctp port 38412 || tcp port 8000 || udp port 8805 || udp port 500 || udp port 4500 || udp port 2152 || ip proto 50' -w ${PCAP} &
            else
                sudo tcpdump -i any 'sctp port 38412 || tcp port 8000 || udp port 8805 || udp port 2152' -w ${PCAP} &
            fi
            ;;
    esac

    SUDO_TCPDUMP_PID=$!
    sleep 0.1
    TCPDUMP_PID=$(pgrep -P $SUDO_TCPDUMP_PID)
    PID_LIST+=($SUDO_TCPDUMP_PID $TCPDUMP_PID)
fi

sudo -E ./bin/upf -c ./config/upfcfg.yaml -l ${LOG_PATH}${LOG_NAME} &
SUDO_UPF_PID=$!
sleep 0.1
UPF_PID=$(pgrep -P $SUDO_UPF_PID)
PID_LIST+=($SUDO_UPF_PID $UPF_PID)

DB_NAME="free5gc"
DB_DROP_COLLECTION=(
    "NfProfile"
    "applicationData.influenceData.subsToNotify"
    "applicationData.subsToNotify"
    "policyData.subsToNotify"
    "exposureData.subsToNotify"
)

MONGO_SCRIPT=""
for COLLECTION in "${DB_DROP_COLLECTION[@]}"
do
    MONGO_SCRIPT+="db.$COLLECTION.drop();"
done
if command -v mongosh &> /dev/null; then
    mongosh "$DB_NAME" --eval "$MONGO_SCRIPT"
else
    mongo "$DB_NAME" --eval "$MONGO_SCRIPT"
fi

sleep 0.1

NF_LIST="nrf amf smf udr pcf udm nssf ausf chf nef"

# SCP is opt-in so the default deployment topology remains unchanged.
if [ $SCP_ENABLE -ne 0 ]; then
    NF_LIST="$NF_LIST scp"
    echo "SCP enabled - will start SCP service"
else
    echo "SCP disabled - skipping SCP service"
fi

# Add BSF to the list only if enabled
if [ $BSF_ENABLE -ne 0 ]; then
    NF_LIST="$NF_LIST bsf"
    echo "BSF enabled - will start BSF service"
else
    echo "BSF disabled - skipping BSF service"
fi

export GIN_MODE=release

for NF in ${NF_LIST}; do
    ./bin/${NF} -c ./config/${NF}cfg.yaml -l ${LOG_PATH}${LOG_NAME} &
    PID=$!
    PID_LIST+=($PID)

    echo "Started ${NF} with PID ${PID}"
    sleep 0.1
done

if [ $N3IWF_ENABLE -ne 0 ]; then
    sudo ./bin/n3iwf -c ./config/n3iwfcfg.yaml -l ${LOG_PATH}${LOG_NAME} &
    SUDO_N3IWF_PID=$!
    sleep 1
    N3IWF_PID=$(pgrep -P $SUDO_N3IWF_PID)
    PID_LIST+=($SUDO_N3IWF_PID $N3IWF_PID)
fi

if [ $TNGF_ENABLE -ne 0 ]; then
    sudo ./bin/tngf -c ./config/tngfcfg.yaml -l ${LOG_PATH}${LOG_NAME} &
    SUDO_TNGF_PID=$!
    sleep 1
    TNGF_PID=$(pgrep -P $SUDO_TNGF_PID)
    PID_LIST+=($SUDO_TNGF_PID $TNGF_PID)
fi

wait ${PID_LIST}
exit 0
