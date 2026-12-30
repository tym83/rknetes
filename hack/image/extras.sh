# What the cluster of the catalog serves to its own Pods (hack/image/addons.py).
# The same files as in /usr/bin: squashfs stores them once.
mkdir -p "$r/usr/lib/rknetes/release"
for source in /work/src/rknetes/cmd/*/main.go; do
    binary=${source%/main.go}; binary=${binary##*/}
    install -m 0755 "$RK_BIN/$binary" "$r/usr/lib/rknetes/release/$binary"
done
install -m 0644 "$RK_BIN/tspu.o" "$RK_BIN/sovereign-16k.o" "$r/usr/lib/rknetes/release/"
