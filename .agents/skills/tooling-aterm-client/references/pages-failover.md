# Publish failover: the daemon follows the pages host's replicas

`publish_page`, `page_list` and `page_remove` go to one pages server, the `--treehouse-pages` address. The pages host keeps replicas of every page (treehouse-servers `docs/pages-replicas.md`, COI-5801), and its list answer names them, so the daemon sends a request to the next server when the first is down.

## The rule

The web client's rule, so a browser and a daemon agree on what "down" means.

* **Down** is a network error, or a 502, 503 or 504, which a gateway sends for a server that is not running. The request did not run, so the next address gets the same request, body whole.
* **Not down** is any other answer, a 4xx or a 500 included. The request ran and was refused, and a second server would only repeat it.
* **Order** is the first server, then the replicas in the order the list named them. A daemon that failed over stays on the replica that answered for a minute (`pagesPrimaryRetry`), then asks the first server again. Every address down answers as the pages host refused, with the last server's error.

## The list

`GET /v1/pages` answers `replicas` (`treehouse.pages.list.v1`). Each list the daemon reads replaces what it held, and an answer naming none clears it.

* **Kept** in `pages-replicas.json` beside `daemon.cert`, `{format: "aterm.pages-replicas.v1", base, replicas}`, 0600, so a restart while the first server is down still has somewhere to go. A file written under another first server is ignored.
* **Shaped** as the web client takes them: https, or http on loopback, an origin with no path, query or user, at most 8, the first server and repeats dropped. The publish token goes only to these.

## Not covered

* **Minting the token** still asks accounts. A cached token (ten minutes) rides through an accounts outage, a new one does not ([COI-5805](https://linear.app/coilyco/issue/COI-5805)).
* **A request in flight** when its server dies is retried only if the transport reported the error before the daemon's call limit (2 minutes). A dial that hangs spends part of it.
