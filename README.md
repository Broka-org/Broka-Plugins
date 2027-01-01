# Broka Plugins · افزونه‌های بروکا

منطق افزونه‌های بومی بروکا در پوشهٔ backend نگهداری می‌شود. نصب روی سرور از طریق بروکاور یا پیشخوان خود سرویس انجام می‌شود. کاربران سایت برای نصب افزونه به Go نیاز ندارند.

## Encrypted conversations

Revision 5 requires the Broka 20 database migration. Upgrade the signed engine and the conversations package together before re-opening a merged site. The server checks access using current IDs. The browser opens archived signed messages with their original sender, reader and scope, pins keys against current accounts, and uses the original account ID for the existing vault. See the [merge guide](https://github.com/Broka-org/Broka/blob/main/docs/release-20.md).

Install the [conversations bundle](plugins/messenger) to add direct messages, small groups and live rooms on Broka's own origin. The existing package ID and encrypted packet format are retained for upgrades. Use the site account, then unlock the message key in the browser. The server does not need a second deployment or a remote messaging URL.

See the [browser code](backend/overlay/web/static/conversations.js), [delivery rules](backend/overlay/internal/forum/conversation_keys.go), [envelope validation](backend/overlay/internal/sealed/envelope.go) and [upgrade notes](https://github.com/Broka-org/Broka/blob/main/docs/release-19.md). Review changes to optional scripts and their integrity attributes together. A changed pinned asset fails the publisher build.

## Publisher workflow

Use the [Broka SDK](https://github.com/Broka-org/Broka) at the commit in `SDK.lock`. A sibling [broka-styles](https://github.com/Broka-org/Broka-Styles) checkout is optional. Build on Linux amd64 with Go 1.26 and Python 3.

```sh
python3 backend/build.py --sdk ../broka --out bin
```

The publisher builds the native extension engine in a disposable copy of the SDK. The overlay contains the product controllers, optional jobs, database query contracts and the inherited-socket entrypoints. A site's main executable remains unchanged. Update the plugin revision when changing a bundle. Update the signed channel version whenever an engine changes. Review all code before signing. Native engines are trusted with product credentials. The [runtime contract](https://github.com/Broka-org/Broka/blob/main/docs/runtime.md) describes the restricted Lua alternative. Only signed releases should be distributed through [Broka Packages](https://github.com/Broka-org/Broka-Packages).

## Optional play and calendar bundles

Install smile-gold, smile-social or smile-pixel for hand-drawn previews with Unicode output. The games arcade-four, arcade-pairs and arcade-orbit use the same play-tools toolbar. Share a Four in a Row move by inserting its B4 code into a draft. Only the user sends the message.

Install composer-scenes, snowfall or blossoms. They depend on season-studio. Open /x/season-studio as administrator to configure the calendar, override dates, motion, weather and idle delay. Visitors can pause effects for their browser. [Operator guide](https://github.com/Broka-org/Broka/blob/main/docs/release-17.md).

## Optional community packages

Install arena with individual game-* packages or calls. Only administrators and delegates with games permission can enter prompts or host elimination brackets. Questions and rooms are empty until explicitly created. The engine is shared by the signed native extensions. Game plugins register their individual names and activate the associated server rules. A new native rule requires publishing an updated engine. Sites do not compile it.

The science package includes KaTeX, its license, auto-render and WOFF2 fonts. Use fenced chart blocks with labels and values arrays for local bar and line charts. The incognito and recorder packages require topic approval from the staff desk. See the [operator guide](https://github.com/Broka-org/Broka/blob/main/docs/release-17.md).

## Broka AI

Install `ai-suite` for all nine tools or select modules individually. `ai-studio` handles the shared UI and preferences. AI requests require server-side authorization and explicit member consent for the configured provider. `ai-brand` uses the Season Studio calendar. `ai-emoji` depends on character design and reactions. No model is bundled and installation never calls the provider. Read the [operator guide](https://github.com/Broka-org/Broka/blob/main/docs/release-18.md) before enabling a connection.
