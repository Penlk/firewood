# Firewood

Учебный интернет-магазин дров для владельцев домов, бань и каминов.
Покупатель выбирает товары и оформляет заявку на доставку или самовывоз;
администратор управляет ассортиментом и адресами выдачи.

Проект подготовлен под ЛР5–6: Vue 3 Composition API, TypeScript, PrimeVue 4 и Vue Router, SPA без SSR.
Тема и собственные макеты подготовлены для согласования с практиком; подтверждение согласования не получено.

- [Запуск, режимы и объяснение кода](frontend/README.md).
- [Доменная модель с полями и полной ERD](frontend/docs/domain.md).
- [Макеты основных экранов](frontend/docs/mockups.md), [единый SVG](frontend/docs/mockups.svg).
- [Проверка требований ЛР5–6](frontend/docs/labs-5-6.md).
- [Будущее обновление каталога по WebSocket](frontend/docs/realtime.md).
- [OpenAPI 3.1](backend/contracts/openapi.yaml).

## Доменная модель

```mermaid
erDiagram
    User ||--o| UserCart : owns
    Cart ||--o| UserCart : assigned_to
    Category ||--o{ Product : contains
    Cart ||--o{ CartItem : contains
    Product ||--o{ CartItem : selected_as
    Category ||--o{ CategoryImage : has
    Image ||--o{ CategoryImage : used_in
    Cart ||--o{ Receipt : produces
    Receipt ||--|{ ReceiptItem : snapshots
```

Все типы — в `frontend/src/types.ts`, начальные данные MSW — в `frontend/src/mocks.ts`.
Есть связи 1:1 (пользователь/корзина), 1:N (категория/товары), M:N (корзины/товары и категории/изображения).

## Запуск

```bash
cd frontend
npm install
npm run dev
```

`npm run dev` запускает MSW с регистрацией и входом по электронной почте и паролю.
Страницы получают данные через HTTP API. Отдельного статического режима нет.
Демо-администратор: `admin@firewood.test`, пароль `FirewoodDemo123!`. Это синтетические данные для показа.
Заявки никуда не отправляются. Настоящий бэкенд будет реализован отдельно.

Код фронтенда находится в `frontend`, контракт будущего API — в `backend/contracts/openapi.yaml`.

На Windows 10/11 можно скачать `start-firewood.ps1` и запустить его из PowerShell:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\start-firewood.ps1
```

Скрипт установит недостающие Node.js LTS (вместе с npm) и Git через `winget`, склонирует
`https://github.com/Penlk/firewood.git` в папку `firewood` в текущем каталоге, установит зависимости
и запустит Vite в mock-режиме на `0.0.0.0:8080`. Если папка уже содержит репозиторий, использует
имеющиеся файлы без обновления. Другую папку можно задать параметром `-ProjectDirectory C:\Projects\firewood`.
Нужен `winget` из приложения App Installer; установщики могут запросить разрешение Windows.
Открыть сайт на этом компьютере: `http://localhost:8080`. Для остановки нажать `Ctrl+C`.
Демонстрационный MSW требует secure context: при открытии по IP из локальной сети понадобится HTTPS.
