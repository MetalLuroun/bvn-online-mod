package {
    import flash.display.Stage;
    import flash.events.Event;
    import flash.events.KeyboardEvent;
    import flash.events.TimerEvent;
    import flash.utils.ByteArray;
    import flash.utils.Timer;
    import flash.utils.getTimer;

    // The original application still controls the round and simulation.
    // The first LAN step starts the shared input timeline. After that,
    // the two real masks drive each step exactly once on both machines.
    public final class ConfirmedInput {
        private var match:OriginalMatch, send:Function, notify:Function;
        private var stage:Stage, engine:*, controller:*, im:*, decoder:*;
        private var seq:uint, turn:uint, ready:Boolean, last:uint, gapAt:int, barrier:uint;
        private var confirmed:Object={}, check:Object={}, history:Object={};
        private var held:int, changed:int, verified:int, timers:int;
        private var repair:Boolean, realign:Boolean;
        private var meter:InputMeter;
        private var sampler:*,lastSent:int=-1,lastBuffer:int=-1,refresh:int;
        private var stepping:Boolean, applied:Object={};
        // Only observe confirmed sequence numbers. A redraw must never tick
        // the engine, advance a MovieClip, sample a key or wait for input.
        private const paint:Timer=new Timer(1000/60);
        private var lastShown:uint,extraShown:Boolean;
        private function onStageFrame(e:Event):void{
            lastShown=seq;
            extraShown=false;
        }
        private function repaint(e:TimerEvent):void{
            if(!ready||stepping||extraShown||seq==lastShown||stage.frameRate>=60)return;
            extraShown=true;
            e.updateAfterEvent();
        }
        // Use the same remapped local keyboard and joystick as the LAN
        // controller. Sampling a separate pad leaves its input cache intact.
        private function sample():int{
            sampler.freeRender();
            return read(sampler);
        }
        private function collect(e:Event):void{
            if(!ready||!match.running)return;
            var mask:int=sample();
            if(controller.actionEnable)meter.capture(mask);
            if(mask!=lastSent||meter.delay!=lastBuffer||++refresh>=3){
                send({t:"keys",seq:seq,pads:mask,buffer:meter.delay});
                lastSent=mask;lastBuffer=meter.delay;refresh=0;
            }
        }
        public function ConfirmedInput(m:OriginalMatch,out:Function,notice:Function){
            match=m;send=out;notify=notice;
            stage=m.main.I.stage;meter=new InputMeter(m);
            paint.addEventListener(TimerEvent.TIMER,repaint);
            engine=m.api(".ctrl::GameRender");
            controller=m.api(".ctrl.game_ctrls::GameCtrl").I;
            im=m.api(".win.input::InputManager").I;
            sampler=m.make(".win.input::GameSocketInput");
            sampler.enabled=true;
            sampler.setInputers(m.lead?[im.key_p1,im.joy_p1]:[im.key_p2,im.joy_p2]);
            stage.addEventListener(Event.ENTER_FRAME,collect,false,16000);
            stage.addEventListener(KeyboardEvent.KEY_DOWN,collect,false,-10000);
            stage.addEventListener(KeyboardEvent.KEY_UP,collect,false,-10000);
            engine.addBefore(before);
            stage.addEventListener(Event.ENTER_FRAME,gate,false,15000);
            if(!m.lead){
                decoder=m.make(".win.ctrls::LockFrameClientLogic");
                stage.addEventListener(Event.EXIT_FRAME,flush);
            }
        }
        public function begin():void{
            if(ready)return;
            turn++;seq=turn<<20;ready=true;gapAt=0;
            lastSent=-1;refresh=0;meter.reset();
            repair=realign=false;
            lastShown=seq;extraShown=false;
            stage.addEventListener(Event.ENTER_FRAME,onStageFrame,false,-10000);
            paint.start();
        }
        public function end():void{
            if(!ready)return;
            ready=false;meter.reset();
            stage.removeEventListener(Event.ENTER_FRAME,onStageFrame);
            paint.reset();
            send({t:"halt",seq:turn});
            engine.isRender=true;
            held=verified=changed=timers=0;
            for(var key:String in confirmed)if(uint(key)>>20<=turn)delete confirmed[key];
            for(key in check)if(uint(key)>>20<=turn)delete check[key];
            history={};applied={};
        }
        public function dispose():void{
            end();
            paint.removeEventListener(TimerEvent.TIMER,repaint);
            stage.removeEventListener(Event.ENTER_FRAME,collect);
            stage.removeEventListener(KeyboardEvent.KEY_DOWN,collect);
            stage.removeEventListener(KeyboardEvent.KEY_UP,collect);
            meter.dispose();
            engine.removeBefore(before);
            stage.removeEventListener(Event.ENTER_FRAME,gate);
            if(!match.lead){

                stage.removeEventListener(Event.EXIT_FRAME,flush);
                if(decoder)decoder.dispose();
            }
        }
        public function receive(m:Object):void{
            if(m.t=="drain"){barrier=uint(m.seq);return}
            var id:uint=uint(m.seq), round:uint=id>>>20;
            if(round<turn||!ready&&round==turn)return;
            if(round>turn+1||(id&0xfffff)>(round==turn?seq&0xfffff:0)+180){
                notify("error","双方帧号不一致，请重新建房。");return;
            }
            if(m.t=="tick"){
                if(match.lead)return;
                if((id&0xfffff)!=1&&id!=last+1){notify("error","房主帧号不连续");return}
                last=id;
                if((id&0xfffff)!=1){
                    if(id<=seq){
                        if(applied[id]!==undefined&&applied[id]!=int(m.pads)){notify("error","输入对不一致");return}
                        if(history[id])compareLate(m,history[id]);
                        delete history[id];delete applied[id];verified++;
                        return;
                    }
                    check[id]=m;advance();
                    return;
                }
            }
            if(id<=seq||confirmed[id]!==undefined)return;
            if(!match.lead&&id>last+90){notify("error","对方未继续确认对战帧。");return}
            confirmed[id]=int(m.pads);
            advance();
        }
        private function ending():Boolean{
            if(!controller.actionEnable)return false;
            var r:* =controller.gameRunData;
            if(!r)return false;
            var p:* =r.p1FighterGroup.currentFighter,q:* =r.p2FighterGroup.currentFighter;
            return p&&q&&(p.hp<=0||q.hp<=0||r.gameTime==0);
        }
        private function advance():void{
            if(!ready||!match.running||stepping)return;
            stepping=true;
            try{
                for(var i:int=0;i<4&&ready&&confirmed[seq+1]!==undefined;i++){
                    // The native guest receives the KO/result via TCP. Do not
                    // simulate past the last hit while it is still in flight.
                    if(!match.lead&&check[seq+1]===undefined&&
                       (ending()||realign||repair&&((seq+1)&0xfffff)%12==0))break;
                    engine.isRender=true;
                    engine.render();
                }
            }finally{engine.isRender=!ready;stepping=false}
        }
        private function flush(e:Event):void{
            if(!barrier||ready&&(barrier>>>20)==turn&&seq<barrier)return;
            send({t:"played",seq:barrier});barrier=0;
        }
        private function gate(e:Event):void{
            if(!ready||!match.running)return;
            if(match.lead&&!(seq&0xfffff))return;
            engine.isRender=false;
            var prev:uint=seq;
            if(confirmed[seq+1]!==undefined)advance();
            if(!ready||seq!=prev)return;
            held++;
            if(!gapAt)gapAt=getTimer();
            else if(getTimer()-gapAt>12000){
                gapAt=0;notify("error","对方未继续推进对局，请重新建房。");
            }
        }
        private function read(s:*):int{
            return (int(s.up())<<9)|(int(s.down())<<8)|(int(s.left())<<7)|(int(s.right())<<6)|
                (int(s.attack())<<5)|(int(s.jump())<<4)|(int(s.dash())<<3)|(int(s.skill())<<2)|
                (int(s.superSkill())<<1)|int(s.special());
        }
        private function before():void{
            if(!ready||!match.running)return;
            var a:* =im.socket_input_p1,b:* =im.socket_input_p2;
            var pair:int;
            if(match.lead&&!(seq&0xfffff)){
                seq++;pair=0;
            }else{
                if(confirmed[seq+1]===undefined){
                    return;
                }
                gapAt=0;pair=int(confirmed[++seq]);delete confirmed[seq];
            }
            if(controller.actionEnable)meter.applied(match.lead?(pair>>>10)&1023:pair&1023);
            var r:* =controller.gameRunData;
            var pixels:int=0,contact:uint=0,state:ByteArray;
            if(r&&controller.actionEnable){
                var p:* =r.p1FighterGroup.currentFighter,q:* =r.p2FighterGroup.currentFighter;
                if(p&&q){
                    pixels=PixelCheck.flags(p.x,p.y,q.x,q.y);
                    contact=PixelCheck.contact(p.x,p.y,q.x,q.y);
                    if((seq&0xfffff)%12==0)state=checkpoint(r,p,q);
                }
            }
            if(match.lead){
                a.applyFrame((pair>>>10)&1023);
                b.applyFrame(pair&1023);
                var message:Object={t:"tick",seq:seq,pads:(read(a)<<10)|read(b),pixels:pixels,contact:contact};
                if(state)message.text=hex(state);
                send(message);
                return;
            }
            a.setSocketData((pair>>>10)&1023);b.setSocketData(pair&1023);
            if(check[seq]){
                var m:Object=check[seq];
                if(int(m.pads)!=pair){notify("error","双方帧输入不一致");return}
                if(m.contact)alignContact(uint(m.contact),int(m.pixels));
                realign=false;
                if(m.text&&state){inspect(decode(m.text),int(m.pixels));repair=false}
                delete check[seq];verified++;
            }else if((seq&0xfffff)>1){
                applied[seq]=pair;
                if(contact||state)history[seq]={contact:contact,state:state};
            }
        }
        // The unmodified LAN clock may have paused independently. Encode the
        // native SYNC payload at the actual frame to keep its decoder usable.
        private function checkpoint(r:*,a:*,b:*):ByteArray{
            var data:ByteArray=new ByteArray();
            data.writeByte(10);data.writeShort(seq&65535);
            data.writeByte(r.round);data.writeByte(int(r.gameTime));
            for each(var f:* in [a,b]){
                data.writeShort(int(f.hp));data.writeShort(int(f.qi));
                data.writeShort(int(f.x));data.writeShort(int(f.y));
            }
            return data;
        }
        private function hex(data:ByteArray):String{
            var out:String="";
            for(var n:int=0;n<data.length;n++)out+=("0"+uint(data[n]).toString(16)).substr(-2);
            return out;
        }
        private function decode(value:String):ByteArray{
            var data:ByteArray=new ByteArray();
            for(var i:int=0;i<42;i+=2)data.writeByte(parseInt(value.substr(i,2),16));
            return data;
        }
        // Late confirmations are diagnostic only. Never apply historical HP
        // or positions to the present. A discrepancy asks for a check at the
        // next matching contact or checkpoint, before either fighter moves.
        private function compareLate(m:Object, prior:Object):void{
            if(m.contact&&prior.contact&&uint(m.contact)!=uint(prior.contact))realign=true;
            var data:ByteArray=prior.state;
            if(!data||!m.text)return;
            var peer:ByteArray=decode(m.text);
            if(data[3]!=peer[3])return;
            for(var i:int=4;i<21;i++)if(data[i]!=peer[i]){
                repair=true;break;
            }
        }
        // The stock host is never modified. On the guest, this runs only
        // for the matching confirmed tick, before the native collision pass.
        private function alignContact(pair:uint,pixels:int):void{
            var r:* =controller.gameRunData;
            if(!r||!controller.actionEnable)return;
            var p:* =r.p1FighterGroup.currentFighter,q:* =r.p2FighterGroup.currentFighter;
            if(!p||!q||Math.abs(p.x-q.x)>128||Math.abs(p.y-q.y)>160)return;
            var x:Number=PixelCheck.matchX(p.x,pair>>>16,pixels&1);
            var u:Number=PixelCheck.matchX(q.x,pair&65535,(pixels>>2)&1);
            if(x==p.x&&u==q.x)return;
            if(x!=p.x)p.x=x;
            if(u!=q.x)q.x=u;
        }
        // Preserve sub-pixel positions when the original integer snapshot
        // already matches. If it differs, use the supplied decoder in the
        // correct round and only at the corresponding game tick.
        private function inspect(bytes:ByteArray,pixels:int):void{
            var r:* =controller.gameRunData;
            if(!r||!controller.actionEnable||bytes[3]!=r.round)return;
            var p:* =r.p1FighterGroup.currentFighter,q:* =r.p2FighterGroup.currentFighter;
            if(!p||!q)return;
            bytes.position=4;
            var seconds:int=bytes.readByte(), equal:Boolean=true;
            for each(var f:* in [p,q]){
                var hp:int=bytes.readShort(),qi:int=bytes.readShort(),x:int=bytes.readShort(),y:int=bytes.readShort();
                if(hp!=int(f.hp)||hp>0&&!f.isAlive||qi!=int(f.qi)||!PixelCheck.agrees(f.x,x,pixels&1)||
                    !PixelCheck.agrees(f.y,y,(pixels>>1)&1))equal=false;
                pixels>>=2;
            }
            // A timer-only difference does not justify snapping two fighters
            // to integer positions. Match the native controller's timer write.
            if(equal){
                if(seconds!=int(r.gameTime)){
                    r.gameTime=seconds;timers++;
                }else verified++;
                return;
            }
            bytes.position=0;decoder.receiveSyncUpdate(bytes);changed++;
        }
    }
}
