#include <Arduino.h>
#include <esp_bt.h>
#include <esp_bt_main.h>
#include <esp_gap_ble_api.h>
#include <esp_bt_device.h>
#include <esp_system.h>
#include <esp32-hal-bt.h>
#include <WiFi.h>
#include <WebServer.h>
#include "secrets.h"

// MiProjLAS2: same on-air payload as the owner's Flipper. No eFuse writes.
static uint8_t data31[]={0x02,0x01,0x05,0x03,0xff,0x00,0x01,0x06,0x08,0x4d,0x49,0x20,0x52,0x43,0x03,0x03,0x12,0x18,0x04,0x0d,0x04,0x05,0x00,0x02,0x0a,0x00,0x04,0xfe,0x98,0x05,0x45};
static_assert(sizeof(data31)==31);
static uint8_t remote[]={0x18,0xbf,0x1c,0x45,0x4b,0x72};
static esp_ble_adv_params_t params={};
enum Phase {FAILED,CONFIGURING,READY,STARTING,ACTIVE,STOPPING,DONE};
static volatile Phase phase=FAILED;
static WebServer http(80);
static uint32_t lastWake=0;
static void gap(esp_gap_ble_cb_event_t event,esp_ble_gap_cb_param_t *p){
 if(event==ESP_GAP_BLE_ADV_DATA_RAW_SET_COMPLETE_EVT && phase==CONFIGURING) phase=p->adv_data_raw_cmpl.status==ESP_BT_STATUS_SUCCESS?READY:FAILED;
 if(event==ESP_GAP_BLE_ADV_START_COMPLETE_EVT && phase==STARTING) phase=p->adv_start_cmpl.status==ESP_BT_STATUS_SUCCESS?ACTIVE:FAILED;
 if(event==ESP_GAP_BLE_ADV_STOP_COMPLETE_EVT && phase==STOPPING) phase=p->adv_stop_cmpl.status==ESP_BT_STATUS_SUCCESS?DONE:FAILED;
}
// doWake runs the exact same advertise-12s-then-stop sequence the serial
// "WAKE" command used (same timings, same cooldown rule), reused by both
// the serial path (bench/debug) and the new HTTP path (HA on the Pi, no
// Mac/Flipper involved). Blocking by design: matches the original.
static bool doWake(){
 if(phase!=READY || (lastWake && millis()-lastWake<60000))return false;
 lastWake=millis();phase=STARTING;
 if(esp_ble_gap_start_advertising(&params)!=ESP_OK)phase=FAILED;
 while(phase==STARTING && millis()-lastWake<2000)delay(5);
 if(phase!=ACTIVE){delay(100);ESP.restart();return false;}
 delay(12000);phase=STOPPING;
 if(esp_ble_gap_stop_advertising()!=ESP_OK)phase=FAILED;
 uint32_t t=millis();while(phase==STOPPING && millis()-t<1500)delay(5);
 if(phase!=DONE){delay(100);ESP.restart();return false;}
 phase=READY;return true;
}
static void handleWake(){
 if(phase!=READY){http.send(409,"text/plain","NOT_READY");return;}
 if(lastWake && millis()-lastWake<60000){http.send(429,"text/plain","COOLDOWN");return;}
 http.send(200,"text/plain","RADIO_ON");
 doWake();
}
static void handlePing(){http.send(200,"text/plain",phase==READY?"XIAO_READY":"NOT_READY");}
void setup(){
 Serial.begin(115200);Serial.setTimeout(300);
 uint8_t base[6],derived[6];
 memcpy(base,remote,6);
 // Four universal addresses on the standard C3 build. Check the actual result.
 base[5]-=2;
 if(esp_base_mac_addr_set(base)!=ESP_OK || esp_read_mac(derived,ESP_MAC_BT)!=ESP_OK) return;
 if(memcmp(derived,remote,6)){
  base[5]+=1;
  if(esp_base_mac_addr_set(base)!=ESP_OK || esp_read_mac(derived,ESP_MAC_BT)!=ESP_OK || memcmp(derived,remote,6)) return;
 }
 if(!btStart() || esp_bluedroid_init()!=ESP_OK || esp_bluedroid_enable()!=ESP_OK) return;
 auto addr=esp_bt_dev_get_address();if(!addr || memcmp(addr,remote,6)) return;
 params.adv_int_min=params.adv_int_max=160; // 100 ms as validated with the Pi
 params.adv_type=ADV_TYPE_NONCONN_IND;params.own_addr_type=BLE_ADDR_TYPE_PUBLIC;
 params.channel_map=ADV_CHNL_ALL;params.adv_filter_policy=ADV_FILTER_ALLOW_SCAN_ANY_CON_ANY;
 if(esp_ble_gap_register_callback(gap)!=ESP_OK)return;
 phase=CONFIGURING;
 if(esp_ble_gap_config_adv_data_raw(data31,sizeof(data31))!=ESP_OK)phase=FAILED;
 // WiFi comes up independently of the BLE phase above: if BLE setup failed
 // (phase==FAILED) /ping and /wake still answer, just reporting NOT_READY,
 // so the Pi can tell "reachable but broken" apart from "unreachable".
 // NOTE: WiFi modem sleep must stay ON when BT is also enabled on this
 // chip, or the coexistence layer aborts at boot ("Should enable WiFi
 // modem sleep when both WiFi and Bluetooth are enabled") - do not call
 // WiFi.setSleep(false) here, confirmed by a real crash dump on first boot.
 WiFi.mode(WIFI_STA);WiFi.setHostname("xiao-miprojlas2");
 WiFi.begin(WIFI_SSID,WIFI_PASSWORD);
 Serial.print("WIFI_CONNECTING to ");Serial.println(WIFI_SSID);
 http.on("/ping",HTTP_GET,handlePing);
 http.on("/wake",HTTP_GET,handleWake);
 http.on("/wake",HTTP_POST,handleWake);
 http.begin();
}
void loop(){
 static uint32_t lastWifiCheck=0;
 static int lastStatus=-99;
 int st=WiFi.status();
 if(st!=lastStatus){
  lastStatus=st;Serial.print("WIFI_STATUS ");Serial.print(st);
  if(st==WL_CONNECTED){Serial.print(" IP=");Serial.println(WiFi.localIP());}
  else Serial.println();
 }
 if(millis()-lastWifiCheck>15000){
  lastWifiCheck=millis();
  if(WiFi.status()!=WL_CONNECTED)WiFi.reconnect();
 }
 http.handleClient();
 if(!Serial.available())return;
 String line=Serial.readStringUntil('\n');line.trim();
 if(line=="PING"){Serial.println(phase==READY?"XIAO_READY":"NOT_READY");return;}
 if(line!="WAKE" || phase!=READY || (lastWake && millis()-lastWake<60000)){Serial.println("REJECTED");return;}
 Serial.println("RADIO_ON");
 Serial.println(doWake()?"RADIO_OFF":"STOP_FAILED");
}
