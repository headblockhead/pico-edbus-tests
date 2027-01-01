# pico-edbus-tests

Tests for [pico-edbus](https://git.edwardh.dev/pico-edbus).

Built using my RP2040 PIO emulator, [pio](https://git.edwardh.dev/pio).

## Why?

What good is a communication protocol if you're unable to prove that it works correctly?
pico-edbus-tests contains a collection of test cases that simulate various common scenarios against an emulated version of the RPi Pico's PIO-based implementation of my 'EDBUS' protocol.

The test cases are deliberately designed to cover all reasonably conceivable variations of each scenario that might be encountered in a hardware setup, such as having nodes with clocks that are out of sync, or nodes which start transmitting at slightly different starting times to each other.
This means that the time taken to run the whole suite of tests may be extreme, depending on your hardware.
Go's testing tools allow you to run only specific cases, which is likely desirable for debugging any issues.
For example, running only the subset of 'SingleBroadcast' tests that have a clock divisor value of 1 could be done with the command `go test -run 'TestSingleBroadcast/clockDivisor=1'`.

## Licensing

This project is licensed under the GNU AGPLv3 licence, due to its dependence on my GNU AGPLv3 licensed emulator '[pio](https://git.edwardh.dev/pio)'.
Note that this is a different licence to the [pico-edbus](https://git.edwardh.dev/pico-edbus) implementation itself, which is separately licensed under the MIT licence.
See [LICENCE.md](LICENCE.md) for the full terms.
