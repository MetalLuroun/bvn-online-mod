package {
    // Only native gameplay values are shared. The host's controls, sound,
    // identity, display preferences and save data stay local. The native
    // CAMERA ZOOM RATE also limits how far moving fighters can separate.
    public final class BattleRules {
        private static const flags:Array=[
            "isStandardLimit","isBankai","isGhostStep","isComboBurden","isSpecialSkill",
            "isReplaceSpecial","isSpecialMisProt","isExactMoving","isInfiniteAttack",
            "isAutoDirect","isSteelBodyFreeze","isGodLevel","originalAssist","isSlowDown",
            "isSkipStart","isAutoMathRandom","isRandomOldFighter"
        ];
        private var config:*,adapter:*,saved:Object;
        public function BattleRules(c:*,a:*){
            config=c;adapter=a;saved={};
            // 3.8.8 removed isRandomOldFighter. Preserve the bit position for
            // older desktop builds but never read or add a missing property.
            for each(var k:String in flags.concat(["fighterHP","fightTime","originalQi","cameraZoomRate","isUploadRecord"])){
                if(k in config)saved[k]=config[k];
            }
            adapter.localRules=saved;
            config.isUploadRecord=false;
        }
        public static function read(c:*):Object{
            var bits:uint=0;
            for(var i:int=0;i<flags.length;i++)if(flags[i] in c&&c[flags[i]])bits|=1<<i;
            return {t:"phase",step:"rules",hp:c.fighterHP,seconds:c.fightTime,qi:c.originalQi,zoom:Math.round(c.cameraZoomRate*100),flags:bits};
        }
        public function apply(data:Object):void{
            // Go validates the numeric ranges. Zero-valued fields may be omitted.
            config.fighterHP=Number(data.hp);
            config.fightTime=int(data.seconds);
            config.originalQi=Number(data.qi||0);
            config.cameraZoomRate=int(data.zoom)/100;
            for(var i:int=0;i<flags.length;i++){
                if(flags[i] in config)config[flags[i]]=(uint(data.flags)&(1<<i))!=0;
            }
        }
        public function restore():void{
            for(var k:String in saved)config[k]=saved[k];
            adapter.localRules=null;
        }
    }
}
