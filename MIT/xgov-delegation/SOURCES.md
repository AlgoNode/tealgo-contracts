# xGov delegation

The port of the Voter of [ValarStaking/xgov-delegation](https://github.com/ValarStaking/xgov-delegation), Copyright (c) 2026 Valar Solutions GmbH, under the MIT License in [LICENSE](LICENSE).

Two files are unchanged copies of build outputs in the same repository at 317002ee45160fd8123b9b7edc279f959ccaf352, `projects/xgov-delegation/smart_contracts/artifacts`. The tests run them around the ports.

| File | What it is |
|---|---|
| `Representative.approval.teal` | The contract that publishes the votes of a representative |
| `XgovRegistryMock.approval.teal` | What the authors use in their tests in place of the xGov Registry. It carries their mock of a proposal |
