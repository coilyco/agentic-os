// Raise Touch ID for treehouse and print ok, refused: <why>, or timeout. COI-4014
ObjC.import('LocalAuthentication');
ObjC.import('Foundation');
function run(argv) {
  var ctx = $.LAContext.alloc.init;
  if (argv[1] === 'quiet') { ctx.interactionNotAllowed = true; }
  var state = { done: false, ok: false, msg: '' };
  ctx.evaluatePolicyLocalizedReasonReply(1, argv[0], function (success, error) {
    state.ok = success;
    if (!success && error) { state.msg = ObjC.unwrap(error.localizedDescription) + ' (' + error.code + ')'; }
    state.done = true;
  });
  var deadline = $.NSDate.dateWithTimeIntervalSinceNow(120);
  while (!state.done && $.NSDate.date.compare(deadline) < 0) {
    $.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(0.05));
  }
  if (!state.done) { return 'timeout'; }
  return state.ok ? 'ok' : 'refused: ' + state.msg;
}
