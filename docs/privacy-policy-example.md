# Privacy policy: example for owners

Your village shows your privacy policy at `/privacy`, and the login screen has a link to it. You write it: it names you, your hosting and the companies that run your villagers' AI models. Until you set one, the page says that there is none yet.

llm-memory-api has a page of its own for the accounts. Its [example](https://github.com/jeffdafoe/llm-memory-api/blob/main/docs/privacy-policy-example.md) is for that one.

This is a starting point and not legal advice.

## How to set it

1. Copy the text below into a file `policy.md` and fill in everything in `[square brackets]`.
2. Read all of it. It is a promise in your name. Check these against your own server:
   - **The companies.** The Activity page of your OpenRouter account shows who runs the models. If you gave a villager another provider, add a row for it.
   - **The days.** The villagers' conversations and the texts to the AI models are in llm-memory-api, and their days are on its Configuration page: `conversation_retention_days` (the text goes after twice that time) and `va_call_log_retention_days`. The days of the logs and the copies are there too.
3. Send it, with the admin account of llm-memory-api. This needs `curl` and `jq`:

   ```bash
   VILLAGE=https://village.example.com
   read -r -p "Username: " NAME; read -r -s -p "Password: " PASSWORD; echo
   TOKEN=$(jq -n --arg username "$NAME" --arg password "$PASSWORD" '$ARGS.named' |
       curl -sS --json @- "$VILLAGE/llm/admin/login" | jq -r .session_token)
   jq -Rs '{key: "privacy_policy", value: .}' policy.md |
       curl -sS --json @- -H "Authorization: Bearer $TOKEN" "$VILLAGE/api/village/umbilical/settings/set"
   ```

The page shows it at once. To change it, send the new file the same way. It is markdown, with tables. HTML is left out.

When a player asks you to delete him, run this on the server. It asks before it does anything, and says at the end what is left to do by hand:

```bash
sudo bash /opt/llm-memory-salem-1692/infrastructure/delete-player.sh USERNAME
```

## The text

```markdown
# [Name of the village] – Privacy Policy

Effective date: [date]

This page is for the players of the village at [village.example.com]. It says what we keep about you, who else gets it, how long we keep it, and what you can ask us to do.

**The short version**

- The villagers are played by AI models. What you say near them goes to the companies that run these models. **Do not tell a villager your real name, your address, or anything private.**
- We keep what you say and do in the village as long as you have a character. If you ask, we delete all of it.
- No ads, no tracking, and we do not sell your data.

## Who we are

The village is run by [your name, and what and where you are], the "controller" of your data under the EU and UK General Data Protection Regulation (GDPR). Contact for anything on this page: [your email address]

You log in with an account of LLM Memory. What we keep about the account itself is in the [LLM Memory policy](https://memory.example.com/privacy).

## What we keep

- **Your character:** name, looks, home, goods, coins, and your place in the story.
- **What you say and do:** each line that you say, your trades, work, letters, notes on doors and court cases, with the time.
- **What the villagers know of you:** who has met you, and what they think of you. They write this themselves, from what you said and did near them.
- **Technical records:** your IP address and the time of each request. When the game gets slow for you, your account name, the place where you were and how slow it was.

In your browser we keep your login, and settings such as the sound. We use nothing there to track you.

## Who else gets it

| Company | What it gets | Why |
|---|---|---|
| [Your hosting company] ([country]) | Everything we store | It runs our server |
| OpenRouter (United States) | What villagers hear and see when you are near them, and their memories of the day | It passes this on to a company that runs the AI model. In [month] these were [companies]. **They can change without notice.** |

The AI companies get your character's name, and not your account name or your IP address.

**Other players and other villages.** Other players can hear you when you are near, as in any game. The village can have roads to villages of other owners. If you travel there, that village gets your character's name and goods, and it hears and stores what you say there. When somebody from another village is near you, his village can hear you too. Its owner is responsible for what he does with that.

## Why we may do this

We need your character, and what you say and do, to run the game that you play (GDPR Art. 6(1)(b), contract). We keep technical records to keep it safe and working (Art. 6(1)(f), legitimate interest).

## How long we keep it

| Data | How long |
|---|---|
| Your character, what you said and did, what villagers think of you, records of slow play | Until you ask us to delete it |
| The villagers' conversations in LLM Memory | 14 days |
| The full text that went to an AI model | 5 days |
| Web server and system logs, with IP addresses | 30 days |
| Copies of the database | 7 days |

The companies above keep what they get for as long as their own rules say.

## What you can ask

You can ask us for a copy of your data, to correct it, to delete it, or to stop or limit how we use it. Write to [your email address] from the email address of your account. If it has none, tell us your account name, and we will agree on a way to be sure that it is yours. We answer within one month.

When we delete you, your character goes at once, with all that you said and did, and what the villagers think of you. Copies and logs follow within the times above. Villagers may still mention your character, or something that you told them, in what they said or remember. What went to the companies above, or to another village, we cannot call back.

You can also complain to the data protection authority of the EU or UK country where you live or work.

## Children

The village is not for children under 16.

## Changes

If we change this page, we change the date at the top.
```
