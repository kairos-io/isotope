.PHONY: all clean test
all: sengu-splash

CFLAGS_COMMON = -std=c99 -Wall -Wextra -Wpedantic

# -O2, not -Os: the ground is arithmetic per pixel, and -O2 draws it faster
# for a few KB more.
sengu-splash: main.c agent.c agent.h masks.h
	@gcc -O2 $(CFLAGS_COMMON) \
		-fno-asynchronous-unwind-tables -fno-unwind-tables -fno-stack-protector \
		-ffunction-sections -fdata-sections -fno-plt -fno-pie -no-pie -flto \
		-Wl,--gc-sections -Wl,--build-id=none -Wl,-z,noseparate-code -Wl,-z,norelro \
		-Wl,--hash-style=gnu -s -o $@ main.c agent.c -lm $(LDFLAGS)

# The password agent protocol on its own: parsing, the title, the retry rule
# and the reply on a real socket.
test_agent: test_agent.c agent.c agent.h
	@gcc -O1 -g $(CFLAGS_COMMON) -o $@ test_agent.c agent.c

test: test_agent sengu-splash
	@./test_agent
	@# A settled frame shows the mark: the palette's brand amber #d9a35b.
	@./sengu-splash --render=test-frame.ppm --at=3 && \
		LC_ALL=C grep -qF "$$(printf '\331\243\133')" test-frame.ppm && \
		echo "splash frame has the mark" || { echo "splash frame has no mark"; exit 1; }
	@# The update story ends on the same mark as the ordinary one.
	@./sengu-splash --render=test-frame.ppm --bare --at=6 && \
		./sengu-splash --render=test-upgrade.ppm --bare --at=6 --upgrade && \
		cmp -s test-frame.ppm test-upgrade.ppm && \
		echo "the update story ends on the mark" || { echo "the update story does not end on the mark"; exit 1; }
	@rm -f test-frame.ppm test-upgrade.ppm

clean:
	@rm -f sengu-splash test_agent test-frame.ppm test-upgrade.ppm *.o
