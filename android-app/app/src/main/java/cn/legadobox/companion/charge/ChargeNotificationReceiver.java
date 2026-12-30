package cn.legadobox.companion.charge;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

public class ChargeNotificationReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context context, Intent intent) {
        if (context == null || intent == null) return;
        String action = intent.getAction();
        if (ChargeMonitorService.ACTION_STOP.equals(action)) {
            ChargeMonitorService.stop(context, true);
        } else if (ChargeMonitorService.ACTION_POLL.equals(action)) {
            ChargeMonitorService.triggerPollFromAlarm(context);
        }
    }
}
