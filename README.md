# Broka Plugins · افزونه‌های بروکا

منطق افزونه‌های بومی فروم و بلاگ در پوشهٔ backend نگهداری می‌شود. نصب روی سرور از طریق بروکاور یا پیشخوان خود سرویس انجام می‌شود. کاربران سایت برای نصب افزونه به Go نیاز ندارند.

## Publisher workflow

Use the [Broka SDK](https://github.com/Broka-org/Broka) at the commit in `SDK.lock`. A sibling [broka-styles](https://github.com/Broka-org/Broka-Styles) checkout is optional. Build on Linux amd64 with Go 1.26 and Python 3.

```sh
python3 backend/build.py --sdk ../broka --out bin
```

The publisher builds the two product engines in a disposable copy of the SDK. The overlay contains the product controllers, optional jobs, database query contracts and the inherited-socket entrypoints. A site's main executable remains unchanged. Update the plugin revision when changing a bundle. Update the signed channel version whenever an engine changes. Review all code before signing. Native engines are trusted with product credentials. The [runtime contract](https://github.com/Broka-org/Broka/blob/main/docs/runtime.md) describes the restricted Lua alternative. Only signed releases should be distributed through [Broka Packages](https://github.com/Broka-org/Broka-Packages).

## Optional play and calendar bundles

Install smile-gold, smile-social or smile-pixel for hand-drawn previews with Unicode output. The games arcade-four, arcade-pairs and arcade-orbit use the same play-tools toolbar. Share a Four in a Row move by inserting its B4 code into a draft. Only the user sends the message.

Install composer-scenes, snowfall or blossoms. They depend on season-studio. Open /x/season-studio as administrator to configure the calendar, override dates, motion, weather and idle delay. Visitors can pause effects for their browser. [Operator guide](https://github.com/Broka-org/Broka/blob/main/docs/release-15.md).
