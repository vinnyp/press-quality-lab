# Offline baseline

Derived before running pql.

- QR22: an anchor ignores the foreign baseline and sends null to the judge. N7 stores only the held checks; C0 checks have no successor. The own verdict remains PASSED (V4), and offline.foreign_baseline is baseline_other_rules.

J4, QE9 and Stored tier: each plain baseline entry copies its own evidence tier. Calls with offline settings retain offline; discovery, the bare call and refusal have no such setting and retain live.

- `4c743b75739bb0fdf5d1a7db8f608e8b6878de0610f7aaf44d9886a0a0c6c777`: QO8; not_run by C0, reason remote (add twice, add once).
- `9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b`: QO8; not_run by C0, reason remote (add twice, count after).
- `d6dc3cd95c0be6e70be785de622873725766581e73375324438490c5b3319577`: QO8; not_run by C0, reason remote (add twice, add again).
