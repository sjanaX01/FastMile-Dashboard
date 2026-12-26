#!/bin/sh
# Local smoke test only. The mock consumes the upload without running it.
set -eu
cd "$(dirname "$0")/.."
unset AOD_HOST AOD_PORT
for test_action in check install update status doctor password-reset; do
    export test_action
    sh -c '
        ssh() {
            case " $* " in *" -o BatchMode=no "*) :;; *) exit 14;; esac
            case " $* " in *" -o StrictHostKeyChecking=yes "*) :;; *) exit 15;; esac
            case " $* " in *" -p 2222 "*" root@192.168.0.1 "*) :;; *) exit 16;; esac
            for arg do remote_cmd=$arg; done
            case "$test_action" in
              check|install|update)
                cmp - dist/fastmile-one.sh || exit 11
                wanted=install
                if [ "$test_action" = check ]; then wanted=check; fi
                case "$remote_cmd" in *" $wanted") :;; *) exit 12;; esac
                printf "%s\n" "$remote_cmd" | sh -n
                ;;
              status|doctor|password-reset)
                case "$remote_cmd" in "export FM_COLOR="*" FM_WIDTH="*"; /bin/sh /systemrw/fastmile $test_action") :;; *) exit 13;; esac
                ;;
            esac
            echo "PASS $test_action"
        }
        . ./run.sh
    ' ./run.sh "$test_action"
done
check_target() {
    sh -c '
        ssh() {
            case " $* " in *" -p 2022 "*" root@10.20.30.1 "*) :;; *) exit 17;; esac
            for arg do remote_cmd=$arg; done
            case "$remote_cmd" in *" install") :;; *) exit 18;; esac
            cmp - dist/fastmile-one.sh || exit 19
            echo "PASS alternate SSH target"
        }
        . ./run.sh
    ' ./run.sh "$@"
}
check_target 10.20.30.1 2022
check_target update --host 10.20.30.1 --port 2022
check_target -p 2022 -H 10.20.30.1
AOD_HOST=10.20.30.1 AOD_PORT=2022 check_target
check_invalid() {
    result=0
    sh -c 'ssh() { exit 99; }; . ./run.sh' ./run.sh "$@" 2>/dev/null || result=$?
    [ "$result" = 1 ] || exit 20
}
check_invalid 192.168.1.256 22
check_invalid 192.168.0.1 0
check_invalid 192.168.0.1 65536
check_invalid --host
check_invalid --port 22 --port 23
check_invalid 192.168.1.2 '22;bad'
echo 'PASS malformed inputs stopped before SSH'
