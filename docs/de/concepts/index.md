# Konzepte

Diese Seiten erklären das Modell hinter CID: was es in einem Repository erkennt, wie daraus eine Pipeline wird und wie
die Steps laufen. Lies zuerst [Pipeline-Modell](pipeline-model.md); die anderen Seiten vertiefen jeweils einen Teil
davon.

- [Pipeline-Modell](pipeline-model.md): Module, Workflows, Stages, Actions, Steps und wie ein Plan entsteht
- [CI-Normalisierung (normalizeci)](normalizeci.md): ein einheitlicher Satz `NCI_*`-Variablen für jedes CI-System und lokale Läufe
- [Modulerkennung (repoanalyzer)](repoanalyzer.md): wie CID die Module eines Repositorys findet
- [Regeln](rules.md): CEL-Ausdrücke und ihre Variablen
- [Artefakte und State](artifacts.md): Aufbau von `.dist/`, Artefakttypen, Weitergabe von Ergebnissen zwischen Jobs
- [Executables](executables.md): wie CID Tools findet und ausführt (Host, Container, Nix)
