<div align="center">

<img src="assets/icon-1024.png" alt="Flint" width="128" height="128">

# Flint

**Нативный десктопный прокси-клиент для macOS, Windows и Linux на ядре mihomo.**

[English](README.md) · **Русский**

<p>
  <a href="https://github.com/oviron/flint/releases/latest"><img src="https://img.shields.io/github/v/release/oviron/flint?style=flat-square&color=FF6B00&logo=github" alt="Последний релиз"></a>
  <a href="https://github.com/oviron/flint/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/oviron/flint/ci.yml?branch=main&style=flat-square&logo=githubactions&logoColor=white&label=CI" alt="Статус CI"></a>
  <a href="https://github.com/oviron/flint/releases/latest"><img src="https://img.shields.io/badge/platforms-macOS%2015%2B%20%7C%20Windows%2010%2B%20%7C%20Linux-162B3D?style=flat-square" alt="Платформы"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/oviron/flint?style=flat-square&color=2B6CB0" alt="Лицензия GPL-3.0"></a>
</p>

<p>
  <a href="#возможности">Возможности</a> ·
  <a href="#скриншоты">Скриншоты</a> ·
  <a href="#установка">Установка</a> ·
  <a href="#обновления-и-проверка-подлинности">Проверка</a> ·
  <a href="#как-это-устроено">Архитектура</a> ·
  <a href="#сборка-из-исходников">Сборка</a> ·
  <a href="https://github.com/oviron/flint-android/blob/main/README.ru.md">Android-версия</a>
</p>

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/macos-servers-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/macos-servers-light.png">
  <img src="docs/screenshots/macos-servers-dark.png" alt="Flint — список серверов на macOS" width="840">
</picture>

</div>

---

Flint объединяет общий Go-движок и нативный интерфейс под каждую систему: **AppKit** на macOS, **WPF** (.NET Framework 4.8) на Windows и **GTK 4 с libadwaita** на Linux. Без Electron, WebView и встроенных рантаймов: при закрытии окно освобождает память, а клиент остаётся в строке меню или в трее.

Внутри работает [oviron/mihomo](https://github.com/oviron/mihomo) — mihomo v1.19.36 с отпечатками свежих браузеров и исправлениями для серверов Xray-core, то же ядро, что и в Android-приложении [oviron/flint-android](https://github.com/oviron/flint-android).

## Возможности

- **Строгий импорт без скрытых потерь:** поддерживает ссылки (`VLESS`, `Hysteria2`, `TUIC`, `Trojan`, `Shadowsocks`, `VMess`), base64-подписки, плоские и полные конфиги Xray JSON (начиная с `0.4.0`), конфиги Clash YAML, записи Throne и QR-коды. Если в записи попадётся неизвестное поле, Flint отклонит её и укажет название поля — вместо того чтобы тихо подключиться без важной настройки.
- **Три режима работы:**
  - **Только порт** *(по умолчанию)* — локальный HTTP/SOCKS5-порт (`127.0.0.1:7890`), настройки системы не меняются.
  - **Системный прокси** — локальный порт плюс автоматическое переключение системного прокси с возвратом прежних настроек при выключении. На Linux работает в GNOME и KDE Plasma.
  - **TUN** — туннель для всего компьютера с опциональной защитой от утечек (`pf` на macOS, WFP на Windows, nftables на Linux): блокирует трафик мимо туннеля (включая IPv6) даже при падении ядра.
- **Политики маршрутизации и редактор:** встроенные режимы (*Россия напрямую*, *Локальные адреса напрямую*, *Всё через сервер*) и свои политики на базе списков доменов, наборов GeoSite/GeoIP и правил mihomo.
- **Реальная задержка и точка выхода:** замер отклика по прогретому соединению, определение страны и IP выхода каждого сервера, график скорости в реальном времени, список открытых соединений с возможностью закрыть любое вручную.
- **Подписки, группы и резервные копии:** автообновление подписок с отображением квоты и даты сброса трафика, объявления и ссылки на поддержку провайдера (`Subscription-Userinfo`, `Subscription-Refill-Date`, `Announce`, `Support-Url`), поддержка Happ-подписок и ссылок `happ://add/` (`0.4.0`, кроме шифрованных `happ://crypt*`), сворачиваемые группы на вкладке «Все серверы», ручные папки серверов (*«Переместить в группу…»* и `flintctl group`), а также полные JSON-бэкапы. В бэкапе ключи серверов, и он не зашифрован: Flint сохраняет его доступным только вашему пользователю, поэтому держите его там, где права на файлы действительно соблюдаются (не, например, на флешке с FAT или exFAT или на диске, где игнорируются владельцы).
- **Два ядра, которые обновляются отдельно:** mihomo встроено, Concord скачивается, когда вы его выберете. Отдельные от приложения релизы приносят новые сборки обоих для каждой системы. Flint берёт только те, что подходят к его версии и чьи подписи Ed25519 и ML-DSA-65 сходятся; см. [Ядро](#ядро).
- **Отчёты по желанию:** отчёты о сбоях и статистика использования выключены, пока вы не согласитесь, а из их текстов удаляются ваши серверы, ключи и адреса; подробности — в [PRIVACY.md](PRIVACY.md) (на английском).
- **Удобство на каждый день:** быстрое управление из строки меню или трея, глобальное сочетание клавиш (macOS и Windows), запуск при входе, доступ из локальной сети с опциональной авторизацией, русский и английский интерфейсы, а также пасхалка — иконка **«Капитан Флинт»** в настройках.

## Скриншоты

<div align="center">
<table>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/macos-routing-dark.png">
        <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/macos-routing-light.png">
        <img src="docs/screenshots/macos-routing-dark.png" alt="Политики маршрутизации" width="420">
      </picture>
      <br><sub><b>Маршрутизация</b> — встроенные и свои политики</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/macos-connections-dark.png" alt="Открытые соединения" width="420">
      <br><sub><b>Соединения</b> — правила, трафик и закрытие сессий</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/linux-servers-dark.png">
        <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/linux-servers-light.png">
        <img src="docs/screenshots/linux-servers-dark.png" alt="Серверы на Linux" width="420">
      </picture>
      <br><sub><b>Linux</b> — те же серверы в окне на GTK 4</sub>
    </td>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/linux-settings-dark.png">
        <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/linux-settings-light.png">
        <img src="docs/screenshots/linux-settings-dark.png" alt="Настройки на Linux" width="420">
      </picture>
      <br><sub><b>Настройки на Linux</b> — ядро, обновления и приватность</sub>
    </td>
  </tr>
</table>
</div>

## Установка

Скачайте нужную сборку в [последнем релизе на GitHub](https://github.com/oviron/flint/releases/latest).

| Платформа | Файл | Требования и примечания |
| :--- | :--- | :--- |
| **macOS** *(Apple Silicon)* | `Flint-<version>-macos-arm64.dmg` / `.zip` | macOS 15+. Перетащите `Flint.app` в «Программы». |
| **Windows** *(установщик)* | `Flint-<version>-windows-<x64\|arm64>-setup.exe` | Windows 10 2004+. Ставится для текущего пользователя без прав администратора. |
| **Windows** *(портативная)* | `Flint-<version>-windows-<x64\|arm64>-portable.zip` | Распакуйте куда угодно; настройки лежат в папке `data\` рядом с `Flint.exe`. |
| **Linux** *(Debian, Ubuntu)* | `Flint-<version>-linux-<x64\|arm64>.deb` | Ubuntu 24.04+, Debian 13+. |
| **Linux** *(Fedora)* | `Flint-<version>-linux-<x64\|arm64>.rpm` | Актуальные выпуски Fedora. |
| **Linux** *(Arch)* | `Flint-<version>-linux-x64.pkg.tar.zst` | Только x86_64. |

Ubuntu 22.04 и Debian 12 не поддерживаются: окну Flint на Linux нужны GTK 4.14 и libadwaita 1.5 или новее.

<details>
<summary><b>Установка на Linux</b></summary>

Пакет называется `flint-desktop`. Проверьте скачанный файл (см. следующий раздел) и поставьте его менеджером пакетов, он сам подтянет всё нужное (GTK 4, libadwaita, nftables, polkit). Подставьте имя своего файла:

```sh
sudo apt install ./Flint-X.Y.Z-linux-x64.deb          # Debian, Ubuntu
sudo dnf install ./Flint-X.Y.Z-linux-x64.rpm          # Fedora
sudo pacman -U ./Flint-X.Y.Z-linux-x64.pkg.tar.zst    # Arch
```

Flint запускается из меню приложений или командой `flint`; вместе с ним ставится и `flintctl`. Перед удалением в режиме «Системный прокси» выйдите из Flint и проверьте, что прежние настройки прокси вернулись (при удалении пакета ошибку их возврата увидеть негде). Удаление:

```sh
sudo apt remove flint-desktop     # Debian, Ubuntu
sudo dnf remove flint-desktop     # Fedora
sudo pacman -R flint-desktop      # Arch
```

При удалении пакета работающий Flint завершается: отключает соединение и возвращает прежние настройки прокси. Вместе с пакетом удаляется и помощник TUN, который пакет поставил. Помощник, поставленный из своей сборки, останется: удалите его командой `sudo flintctl helper uninstall` из этой сборки.

Серверы и настройки остаются в `~/.config/flint`, а если был включён переключатель **Запускать при входе**, то и файл `~/.config/autostart/io.github.oviron.flint.desktop` (если задана `XDG_CONFIG_HOME`, оба лежат в ней, а не в `~/.config`). Чтобы убрать и их:

```sh
rm -rf ~/.config/flint ~/.config/autostart/io.github.oviron.flint.desktop
```

- **Значок в трее:** Flint выводит его через StatusNotifierItem; такие значки показывают KDE Plasma, Xfce и Cinnamon, а GNOME только с расширением AppIndicator. Без значка Flint всё равно работает: запуск Flint из меню приложений открывает его окно, а в главном меню окна есть **Отключить** и **Завершить Flint**. В Wayland уже открытое окно поверх других поднимают запуск из меню приложений и значок в трее или его меню; команда `flint` из терминала этого не может, и оболочка показывает вместо этого уведомление.
- **TUN:** при первом выборе TUN Flint попросит пароль администратора, чтобы поставить помощника: службу systemd, которая держит туннель.
- **Системный прокси:** работает в GNOME и KDE Plasma, а также в окружениях, которые берут настройки прокси у GNOME (Cinnamon, Budgie). В остальных выберите режим **Только порт** и направьте программы на `127.0.0.1:7890`.
- **Защита от утечек:** в режиме TUN она закрывает трафик самого компьютера, но не тот, что он пересылает для контейнеров и виртуальных машин. Как и на других системах, локальная сеть остаётся доступной в обход туннеля.
- **Обновления:** когда менеджер пакетов ставит новую версию, работающий Flint сам перезапускается в ней и пробует снова подключиться, если был подключён; если через минуту соединение всё ещё выключено, включите его сами. Туннель, включённый командой `flintctl on` без приложения, возвращается сам, как только перезапустится помощник. В режиме TUN с полной защитой трафик мимо туннеля остаётся заблокированным, пока перезапускается помощник.
- **Чего нет на Linux:** глобального сочетания клавиш для подключения.

</details>

<details>
<summary><b>Первый запуск и неподписанные сборки</b></summary>

- **macOS:** приложение пока без нотаризации Apple. При первом запуске откройте его, затем перейдите в **Системные настройки → Конфиденциальность и безопасность → Всё равно открыть**, либо снимите карантин в терминале:
  ```sh
  xattr -dr com.apple.quarantine /Applications/Flint.app
  ```
- **Windows:** при первом запуске может сработать SmartScreen. Нажмите **Подробнее → Выполнить в любом случае**.
- **Linux:** пакеты не подписаны, своего репозитория у Flint пока нет. Перед установкой сверьте файл с `SHA256SUMS` и аттестацией (подробнее в разделе [Обновления и проверка подлинности](#обновления-и-проверка-подлинности)):
  ```sh
  sha256sum -c SHA256SUMS --ignore-missing
  gh attestation verify Flint-X.Y.Z-linux-x64.deb -R oviron/flint
  ```

</details>

<details>
<summary><b>Портативный режим и удаление системного помощника TUN</b></summary>

- **Портативный режим (Windows):** файл `portable` рядом с `Flint.exe` переносит хранилище в папку `data\` рядом с программой (удобно для флешки). Внутри лежат ключи серверов — храните папку в безопасном месте. Одновременно работает только один экземпляр Flint.
- **Удаление помощника TUN:** если вы включали TUN, в системе установлен привилегированный помощник — он не удаляется вместе с приложением. Перед удалением Flint (или перед тем как забрать флешку с чужого ПК) отключите соединение и нажмите **Настройки → Системный помощник → Удалить**, либо выполните команду:
  ```sh
  # macOS
  sudo /Applications/Flint.app/Contents/MacOS/flintctl helper uninstall
  ```
  ```powershell
  # Windows (PowerShell от имени администратора, из папки приложения)
  .\flintctl.exe helper uninstall
  ```
  На Linux помощник, поставленный пакетом, удаляется вместе с ним; `sudo flintctl helper uninstall` удалит только помощника, а приложение оставит.

</details>

## Обновления и проверка подлинности

Flint проверяет новые релизы на GitHub раз в сутки (отключается в настройках). Установленные копии на macOS и Windows сами скачивают, проверяют и ставят обновление; портативная копия открывает страницу релиза. На Linux Flint сообщает о новой версии в меню трея и в настройках и по нажатию открывает страницу релиза; новый пакет ставится менеджером пакетов, а работающий Flint сам перезапускается в новой версии.

Обновление предлагается и устанавливается только если:
1. Файл `SHA256SUMS.sig` проходит проверку по встроенному в приложение публичному ключу **Ed25519**, а `SHA256SUMS.mldsa65.sig`, если он есть в релизе, — по ключу **ML-DSA-65**.
2. Контрольная сумма SHA-256 скачанного архива совпадает с записью в подписанном `SHA256SUMS`.

Для всех файлов релиза также публикуются **SLSA-аттестации GitHub**, подтверждающие сборку из конкретного тега и workflow:

```sh
shasum -a 256 -c SHA256SUMS --ignore-missing    # на Linux: sha256sum
gh attestation verify Flint-<version>-macos-arm64.dmg -R oviron/flint
```

## Как это устроено

- **Минимум прав по умолчанию:** режимы *Только порт* и *Системный прокси* запускают ядро дочерним процессом от вашего пользователя. Выход из Flint сразу останавливает соединение.
- **Привилегированный помощник только для TUN:** права администратора нужны, только чтобы поставить, обновить или удалить помощника (`launchd`-демон на macOS, служба Windows на Windows, служба systemd на Linux); впервые Flint попросит их при первом включении TUN. Помощник не принимает сырой YAML из UI — он проверяет типизированные структуры серверов и правил и сам компилирует конфиг для ядра.
- **Защита от утечек после перезагрузки:** правила защиты TUN не переживают перезагрузку компьютера. С загрузки и до того, как Flint снова подключится в режиме TUN, трафик идёт напрямую. При включённых **Запускать при входе** и **Подключаться при запуске Flint** Flint подключается сразу после входа в систему; на Linux, где Flint может запуститься раньше, чем ответит его помощник, он пробует ещё до двух минут. Если не получилось, трафик идёт напрямую, пока вы не подключитесь.
- **Окно по требованию:** на Windows и Linux окно работает отдельным процессом: запускается, когда вы его открываете, и завершается при закрытии. Движок и значок в трее остаются в `Flint.exe` или `flint`.
- **Встроенный CLI:** утилита `flintctl` позволяет импортировать серверы, управлять политиками, замерять задержку и включать TUN из терминала. Запустите `flintctl` без аргументов для справки.

## Ядро

В Flint встроено ядро [mihomo](https://github.com/MetaCubeX/mihomo) с отпечатками свежих браузеров (Chrome 155, Firefox 158) и исправлениями для серверов Xray-core: [oviron/mihomo](https://github.com/oviron/mihomo/blob/compat/README.ru.md) `v1.19.36-flint.3`. Первая часть версии — версия mihomo у авторов, вторая — номер нашей сборки на ней.

Вместо него может работать [Concord](https://github.com/oviron/concord) — ядро на Rust, которое читает те же конфигурации. В приложение оно не входит: Flint скачивает его, когда вы его выберете. По умолчанию работает mihomo.

- **Выбор:** **Настройки › Система › Ядро** или `flintctl core use concord` и `flintctl core use mihomo`. Выбор начинает работать со следующего подключения, во всех трёх режимах и при замере задержки; серверы, политики и настройки остаются прежними.
- **Чем отличается Concord:** если он не может запустить сервер в точности так, как тот импортирован, он отказывается и называет причину, а не работает без настройки. Исключение — отпечатки браузеров, и об этом пишет журнал ядра: без REALITY вместо Firefox и Safari отправляется отпечаток Chrome, а вместо Chrome 155 и Edge — более старый Chrome; с REALITY так же заменяется `360`. Если сервер по обычному TLS должен видеть именно Firefox, оставьте mihomo.

- **Обновление:** раз в сутки, если включена проверка обновлений, Flint ищет новую сборку и предлагает её в **Настройки › Система › Ядро**; вручную — `flintctl core update`. Обновление mihomo работает вместо встроенного ядра, пока не нажать **Вернуть встроенное** (`flintctl core remove`) или пока обновление приложения не принесёт более новое. Оно начинает работать со следующего подключения: ради смены ядра Flint не разрывает работающее соединение, а вместе с ним и защиту от утечек. Для TUN помощник нужно установить заново с новым ядром, Flint попросит об этом перед запуском туннеля; до этого туннель работает на ядре помощника.
- **Откуда берутся ядра:** из релизов этого репозитория с тегом `core-<API>.<номер>`, которые собирает его workflow (`scripts/cores.sh`), с подписанным `SHA256SUMS`. Число API говорит, какие версии Flint и ядра понимают друг друга: Flint берёт ядро только своего API и никогда — старее того, с которым собран сам. Сборка, сделанная вручную, ничего не скачивает: в ней есть встроенное ядро и Concord, если его собрали из исходников командой `scripts/cores.sh beside`.
- **Проверки:** прежде чем сохранить загрузку, Flint проверяет обе подписи `SHA256SUMS` ключами, встроенными в приложение, хеш файла и то, что программа называет себя тем релизом, что указан в имени. Для TUN установщик помощника работает с правами администратора и сам проверяет загрузку ещё раз, прежде чем скопировать её туда, где её может изменить только система; помощник возвращается к встроенному ядру, если копия больше не подходит, например после обновления.

## Сборка из исходников

<details>
<summary><b>Инструкции для macOS, Windows, Linux и выпуска релизов</b></summary>

**macOS** (Go + Xcode Command Line Tools):

```sh
make check   # gofmt, go vet, go test
make app     # собирает dist/Flint.app с ad-hoc подписью
```

**Windows** (Go + .NET SDK):

```powershell
windows\build.ps1   # собирает дистрибутив в dist\windows\Flint
```

**Linux** (Go версии из `go.mod` и инструменты сборки окна; команды для Ubuntu 24.04):

```sh
sudo apt install valac meson ninja-build pkg-config libgtk-4-dev libadwaita-1-dev \
  libjson-glib-dev libqrencode-dev libzbar-dev
linux/build.sh             # или make linux: всё в dist/linux/flint
linux/build.sh --package   # ещё и пакеты deb, rpm, а на x86_64 и для Arch; нужен nfpm
```

Скрипт собирает под архитектуру своей машины (x86_64 или aarch64); кросс-компиляцию окна он не делает.

Подробности структуры, ограничений и проверок — в [AGENTS.md](AGENTS.md).

**Выпуск релиза:** добавьте описание версии в [CHANGELOG.md](CHANGELOG.md), поставьте тег `vX.Y.Z` и отправьте его — workflow `release.yml` сам соберёт все платформы, создаст аттестации, подпишет и опубликует релиз:

```sh
git tag -a v0.1.0 -m v0.1.0 && git push origin v0.1.0
```

</details>

## Экосистема Flint

Flint устроен как набор небольших независимых репозиториев. Приложения и Android JNI-библиотека — самостоятельные проекты, а форки `mihomo` и `utls` — **временные наборы патчей**, которые существуют только пока апстрим отстаёт по конкретным актуальным фичам (свежие TLS-отпечатки браузеров и совместимость с Xray-core 26.12.22); по мере принятия изменений в апстриме патчи убираются.

```mermaid
flowchart LR
  FD["<b>oviron/flint</b><br/>macOS · Windows · Linux"] --> MH
  FA["<b>oviron/flint-android</b><br/>Android-клиент"] --> LM["<b>oviron/libmihomo-android</b><br/>Android JNI .aar"]
  LM --> MH["<b>oviron/mihomo</b><br/>временные патчи"]
  MH --> UT["<b>oviron/utls</b><br/>временные патчи"]
  MH -. "ребейз на теги" .-> UP["MetaCubeX/mihomo"]
  FD -. "по выбору" .-> CO["<b>oviron/concord</b><br/>форк concord-net/concord"]
```

| Репозиторий | Роль | Статус |
| :--- | :--- | :--- |
| **[oviron/flint](https://github.com/oviron/flint/blob/main/README.ru.md)** | Нативный десктопный клиент (macOS AppKit, Windows WPF, Linux GTK 4) | Самостоятельный продукт |
| **[oviron/flint-android](https://github.com/oviron/flint-android/blob/main/README.ru.md)** | Android-клиент (Flutter + Kotlin Material 3) | Самостоятельный продукт |
| **[oviron/libmihomo-android](https://github.com/oviron/libmihomo-android/blob/main/README.ru.md)** | Отдельная Android JNI-библиотека `.aar` поверх mihomo | Самостоятельная библиотека |
| **[oviron/mihomo](https://github.com/oviron/mihomo/blob/compat/README.ru.md)** | Патчи поверх `MetaCubeX/mihomo` | Временный форк до апстрима |
| **[oviron/utls](https://github.com/oviron/utls/blob/oviron/README.ru.md)** | Firefox 158, Chrome 155, фикс P-256 key share и zstd CVE | Временный форк до апстрима |

## Лицензия и благодарности

Распространяется под лицензией **GNU General Public License v3.0**. См. [LICENSE](LICENSE).

- [MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo) — ядро прокси (GPL-3.0).
- [WireGuard for Windows](https://git.zx2c4.com/wireguard-windows) — работа с фильтрами WFP в `internal/wfp` (MIT).
