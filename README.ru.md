# Magic Remote Bridge

[English](README.md) | **Русский**

Управление **Android TV** приставкой по локальной сети с пульта **LG Magic Remote** (телевизор LG на webOS): аэромышь (гироскоп), скролл колёсиком, клики, навигация и ввод текста с экранной клавиатуры LG (латиница, цифры, пунктуация, **русская и украинская кириллица**).

---

## Архитектура

```text
[LG Magic Remote]
        │
        ▼
[LG webOS TV: com.magicremote.bridge + .service]
  • Прозрачный floating-оверлей поверх HDMI
  • Захват гироскопа (com.webos.service.mrcu) и кнопок пульта
  • Автовыход при нажатии Home / смене фокуса (SSAP 127.0.0.1:3000)
  • Автоопределение языка системы (EN / RU / UK)
        │
        │  WebSocket (бинарные фреймы 0x00..0x05)
        ▼
[Android TV (root): com.magicremote.bridge (Magic Remote Bridge)]
  • ReceiverService + UI (MainActivity): порт, автозапуск, язык (EN / RU / UK)
  • libmagicremotebridge.so (Go): создаёт виртуальные /dev/uinput устройства
    (MagicRemoteBridgeMouse + MagicRemoteBridgeKeyboard)
  • Прямой ввод ASCII/цифр через EV_KEY + вставка UTF-8 через Clipboard + Ctrl+V
```

---

## Возможности

### На стороне LG TV (`webos-tv/`)
- **Графическое меню настроек** прямо на экране ТВ:
  - **IP приставки Android** и **Порт сервиса** (по умолчанию `41230`)
  - Выбор целевого входа **HDMI 1–4** (по умолчанию `HDMI 3`)
  - **Скорость курсора** (`50` / `75` / `105`)
  - **Язык интерфейса** (`Авто (язык ТВ)` / `English` / `Русский` / `Українська`)
  - Переключатель **Автозахват при возврате на HDMI** (автоматически возвращает управление при обратном переключении на HDMI)
  - Переключатель **Автозапуск с телевизором** (`ActivityManager` + `/var/lib/webosbrew/init.d/95-magicremote-bridge`)
  - Кнопка **Проверить связь** (`/health`)
- **Без мелькания при возврате на HDMI:** экран настроек скрыт до первого рендера, поэтому при автоматическом включении оверлея силуэт окна не появляется.

### На стороне Android TV (`android-app/` + `android-daemon/`)
- **Полноценное Android-приложение** `Magic Remote Bridge` (`com.magicremote.bridge`) — отображается в списке установленных приложений, на главном экране Android TV (Leanback Banner) и удаляется стандартно через *Настройки → Приложения* без сторонних `init.d`-скриптов (`-watch-exe` автоматически завершает демон при удалении APK).
- **Графический интерфейс и настройки:**
  - Настройка **порта подключения** (`1024–65535`) прямо в приложении
  - Кнопки **Запустить**, **Остановить**, тумблер **Автозапуск** (`BootReceiver` по `BOOT_COMPLETED`) и переключатель **Язык** (`Авто / EN / RU / UK`)
  - Живой статус `/dev/uinput`, адрес `ws://` и веб-панель `http://<IP>:<PORT>/?lang=ru|uk|en`, счётчик пакетов и поле проверки ввода
- **Поддержка раскладок:**
  - Английский текст, цифры и базовая пунктуация вводятся напрямую как аппаратные нажатия `/dev/uinput`.
  - Русская и украинская кириллица и прочие не-ASCII символы передаются через встроенный локальный мост приложения (`ClipboardManager` + `Ctrl+V`).
- **Мультиархитектура:** в APK упаковываются бинарники для **`armeabi-v7a`** и **`arm64-v8a`**.

---

## Управление с пульта LG Magic Remote

| Кнопка пульта LG | Действие на Android TV |
| :--- | :--- |
| Перемещение пульта | Движение курсора мыши (`MagicRemoteBridgeMouse`) |
| Нажатие на колёсико / **OK** | Левая кнопка мыши (зажатие > `1.2 с` или смещение при удержании — drag / длинный клик) |
| Прокрутка колёсика | Вертикальный скролл (`REL_WHEEL`) |
| **Жёлтая кнопка** | Правая кнопка мыши (`BTN_RIGHT`) |
| **Синяя кнопка** | Открыть/скрыть экранную клавиатуру LG (`EN` / `RU` / `UK` / `123`) |
| **Красная кнопка** | Android **Home** |
| **Зелёная кнопка** | Android **Menu** |
| **Back** (`461`) | Android **Back** |
| **Крестовина**, **0–9**, мультимедиа, **CH+/-** | Навигация, цифры и медиа-клавиши |
| **Home** на пульте LG (или смена входа) | Закрывает оверлей и возвращает пульт телевизору |

---

## Совместимость и ограничения

### LG webOS
- **Проверено на реальном устройстве:** **webOS 5.5** с root (`webOS Homebrew Channel`).
- **Ограничения для webOS 6 / 22 / 23 / 24:**
  - **Нужен root для автозапуска и SSH-установки:** `/var/lib/webosbrew/init.d/95-magicremote-bridge` и `appInstallService/dev/install` работают только на ТВ с root (`webosbrew`). В обычном Developer Mode без root автозапуск через `init.d` недоступен.
  - **Новые политики webOS:** начиная с webOS 6, LG усилила ограничения для прозрачных `floating`-окон поверх HDMI и постепенно переводит `com.webos.service.mrcu` на `sensor2/getSensorEventData`.
  - **Локальный SSAP:** отслеживание HDMI работает через `127.0.0.1:3000`. На ТВ должен быть включён доступ *LG Connect Apps* (первое сопряжение сохраняется в `SsapClientKey`); на webOS 23/24 может требоваться порт `3001`/`wss://`.

### Android / Android TV
- **Проверено на реальном устройстве:** **Android 9** (`armeabi-v7a`, slimBOXtv с root).
- **Поддерживаемые версии и ABI:** `minSdk 24` (Android 7.0+), `targetSdk 34` (Android 14), рассчитано на **Android 9 и выше** (`armeabi-v7a` и `arm64-v8a`).
- **Обязателен root (`su`):** системный `/dev/uinput` недоступен без прав суперпользователя (на прошивках с `Magisk` запрос root нужно подтвердить один раз при первом запуске).
- **Ввод кириллицы:** работает через `ClipboardManager` + `Ctrl+V`; в редких кастомных полях, блокирующих системную вставку `Ctrl+V`, будут работать только латиница и цифры.

---

## Сборка, установка и релизы в GitHub

### Установка на ТВ через webOS Homebrew Channel
Добавьте адрес репозитория в **Homebrew Channel → Настройки → Репозитории → Добавить репозиторий**:
```text
https://github.com/Shexovtsoff/magic-remote-bridge/releases/latest/download/repo.json
```
После этого **Magic Remote Bridge** можно устанавливать и обновлять прямо с пульта ТВ (а на приставку Android TV установите `MagicRemoteBridge.apk` из раздела [Releases](https://github.com/Shexovtsoff/magic-remote-bridge/releases/latest)).

### Быстрая установка на оба устройства (с ПК)
```bash
python deploy.py --android-ip 192.168.1.4 --tv-ip 192.168.1.5
```
Флаги: `--skip-android`, `--skip-tv`, `--tv-user`, `--tv-pass`, `--adb`.

### Сборка отдельных компонентов
1. **Тесты Go:** `cd android-daemon && go test -v ./...`
2. **Android APK (`MagicRemoteBridge.apk`):** `python android-app/build_apk.py`
3. **webOS IPK:** `python webos-tv/pack_ipk.py`

### Релизы на GitHub
При пуше тега вида `v0.0.2` (`git tag v0.0.2 && git push origin v0.0.2`) workflow [.github/workflows/release.yml](.github/workflows/release.yml) автоматически соберёт и прикрепит к релизу готовые `MagicRemoteBridge.apk`, `com.magicremote.bridge_*.ipk`, `repo.json` и `sha256sums`.

---

## Благодарности
- [Cathwyler/MagicRemoteService](https://github.com/Cathwyler/MagicRemoteService) — бинарный WebSocket-протокол и математика датчиков `com.webos.service.mrcu`.
- **webOS Homebrew (`webosbrew.org`)**.
