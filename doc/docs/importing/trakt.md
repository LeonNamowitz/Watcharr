---
sidebar_position: 3
---

# Trakt

:::info Backup?
You may consider a backup of your server before starting any import. They are not easily reversible, though we do our best to ensure they are accurate and bug free!
:::

1. In Trakt, open your account settings and request an export of your data. Trakt gives you a `.zip` file.
2. In Watcharr, open `Import` and select (or drop) the `.zip` file on `Trakt ZIP`. Do not unpack it first.
3. Keep the page open to follow the progress. Problems with single items are listed when the import is done.

What is imported:

- Your watched history, including episodes and dates.
- Your watchlist, as `Planned`.
- Your ratings, for items in your history or watchlist.
- Your personal lists, as tags. An item is only tagged if it is also in your history or watchlist.

This can take a while, depending on how large your Trakt history is. If you think it has frozen or isn't working, try checking your server logs to see if it is doing anything.
